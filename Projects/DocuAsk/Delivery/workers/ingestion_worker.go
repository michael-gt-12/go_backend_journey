package workers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	domain "docuask/Domain"
)

// ChunkSaver persists extracted chunks and transitions a document to ready atomically.
type ChunkSaver interface {
	SaveChunksAndMarkReady(
		ctx context.Context,
		documentID, workspaceID string,
		pageCount int,
		embedModel string,
		chunks []domain.TextChunk,
		vectors [][]float32,
	) error
}

// IngestionWorkerConfig configures the background document ingestion pool.
type IngestionWorkerConfig struct {
	WorkerCount      int
	PollInterval     time.Duration
	RecoveryInterval time.Duration
	StuckAfter       time.Duration
	EmbedBatchSize   int
	DBTimeout        time.Duration
	JobTimeout       time.Duration
}

// IngestionWorkerPool claims uploaded documents, extracts text, chunks, embeds, and stores them.
type IngestionWorkerPool struct {
	repo      domain.DocumentRepository
	chunks    ChunkSaver
	store     domain.ObjectStore
	extractor domain.TextExtractor
	chunker   domain.TextChunker
	embedder  domain.Embedder
	cfg       IngestionWorkerConfig

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewIngestionWorkerPool creates an IngestionWorkerPool with defaults for unset fields.
func NewIngestionWorkerPool(
	repo domain.DocumentRepository,
	chunks ChunkSaver,
	store domain.ObjectStore,
	extractor domain.TextExtractor,
	chunker domain.TextChunker,
	embedder domain.Embedder,
	cfg IngestionWorkerConfig,
) *IngestionWorkerPool {
	if cfg.WorkerCount <= 0 {
		cfg.WorkerCount = 2
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 2 * time.Second
	}
	if cfg.RecoveryInterval <= 0 {
		cfg.RecoveryInterval = 1 * time.Minute
	}
	if cfg.StuckAfter <= 0 {
		cfg.StuckAfter = 10 * time.Minute
	}
	if cfg.EmbedBatchSize <= 0 {
		cfg.EmbedBatchSize = 32
	}
	if cfg.DBTimeout <= 0 {
		cfg.DBTimeout = 10 * time.Second
	}
	if cfg.JobTimeout <= 0 {
		cfg.JobTimeout = 5 * time.Minute
	}

	return &IngestionWorkerPool{
		repo:      repo,
		chunks:    chunks,
		store:     store,
		extractor: extractor,
		chunker:   chunker,
		embedder:  embedder,
		cfg:       cfg,
	}
}

// Start launches the ingestion worker goroutines and stuck-document recovery loop.
func (p *IngestionWorkerPool) Start(parentCtx context.Context) {
	ctx, cancel := context.WithCancel(parentCtx)
	p.cancel = cancel

	p.recoverOnce(ctx)

	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		p.runRecoveryLoop(ctx)
	}()

	for i := 0; i < p.cfg.WorkerCount; i++ {
		workerID := i + 1
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			p.runWorker(ctx, workerID)
		}()
	}
}

// StopAndWait stops claiming new documents and waits for in-progress jobs to finish (NFR-7).
func (p *IngestionWorkerPool) StopAndWait(shutdownCtx context.Context) error {
	if p.cancel != nil {
		p.cancel()
	}

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-shutdownCtx.Done():
		return shutdownCtx.Err()
	}
}

func (p *IngestionWorkerPool) runRecoveryLoop(ctx context.Context) {
	ticker := time.NewTicker(p.cfg.RecoveryInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.recoverOnce(ctx)
		}
	}
}

func (p *IngestionWorkerPool) recoverOnce(ctx context.Context) {
	dbCtx, cancel := context.WithTimeout(ctx, p.cfg.DBTimeout)
	defer cancel()

	recovered, err := p.repo.RecoverStuckDocuments(dbCtx, p.cfg.StuckAfter)
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("stuck-document recovery error: %v", err)
		return
	}
	if recovered > 0 {
		log.Printf("recovered %d stuck processing document(s)", recovered)
	}
}

func (p *IngestionWorkerPool) runWorker(ctx context.Context, workerID int) {
	for {
		if ctx.Err() != nil {
			return
		}

		claimCtx, cancelClaim := context.WithTimeout(ctx, p.cfg.DBTimeout)
		doc, err := p.repo.ClaimNextDocument(claimCtx)
		cancelClaim()

		if err != nil {
			if !errors.Is(err, context.Canceled) {
				log.Printf("worker %d claim document error: %v", workerID, err)
			}
			if !sleepWithContext(ctx, p.cfg.PollInterval) {
				return
			}
			continue
		}

		if doc == nil {
			if !sleepWithContext(ctx, p.cfg.PollInterval) {
				return
			}
			continue
		}

		p.processDocument(workerID, *doc)
	}
}

func (p *IngestionWorkerPool) processDocument(workerID int, doc domain.Document) {
	jobCtx, cancelJob := context.WithTimeout(context.Background(), p.cfg.JobTimeout)
	defer cancelJob()

	data, err := p.store.Get(jobCtx, doc.StoredPath)
	if err != nil {
		p.failDocument(workerID, doc.ID, fmt.Sprintf("fetch stored file: %v", err))
		return
	}

	pages, err := p.extractor.ExtractPages(doc.ContentType, data)
	if err != nil {
		p.failDocument(workerID, doc.ID, err.Error())
		return
	}

	chunks := p.chunker.ChunkPages(pages)
	if len(chunks) == 0 {
		p.failDocument(workerID, doc.ID, domain.ErrNoExtractableText.Error())
		return
	}

	vectors := make([][]float32, 0, len(chunks))
	for start := 0; start < len(chunks); start += p.cfg.EmbedBatchSize {
		end := start + p.cfg.EmbedBatchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		texts := make([]string, 0, end-start)
		for _, ch := range chunks[start:end] {
			texts = append(texts, ch.Content)
		}
		batchVecs, err := p.embedder.Embed(jobCtx, texts)
		if err != nil {
			p.failDocument(workerID, doc.ID, fmt.Sprintf("embed chunks: %v", err))
			return
		}
		if len(batchVecs) != len(texts) {
			p.failDocument(workerID, doc.ID, "embedder returned mismatched vector count")
			return
		}
		vectors = append(vectors, batchVecs...)
	}

	maxPage := 1
	for _, pg := range pages {
		if pg.Page > maxPage {
			maxPage = pg.Page
		}
	}

	dbCtx, cancelDB := context.WithTimeout(context.Background(), p.cfg.DBTimeout)
	defer cancelDB()
	if err := p.chunks.SaveChunksAndMarkReady(
		dbCtx,
		doc.ID,
		doc.WorkspaceID,
		maxPage,
		p.embedder.Model(),
		chunks,
		vectors,
	); err != nil {
		p.failDocument(workerID, doc.ID, fmt.Sprintf("save chunks: %v", err))
		return
	}
}

func (p *IngestionWorkerPool) failDocument(workerID int, docID, msg string) {
	log.Printf("worker %d document %s failed: %s", workerID, docID, msg)
	dbCtx, cancel := context.WithTimeout(context.Background(), p.cfg.DBTimeout)
	defer cancel()
	if err := p.repo.MarkDocumentFailed(dbCtx, docID, msg); err != nil {
		log.Printf("worker %d mark document %s failed error: %v", workerID, docID, err)
	}
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
