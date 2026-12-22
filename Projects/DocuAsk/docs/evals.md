# DocuAsk — RAG Evaluation Report

- **Generated:** 2026-12-22T12:34:36Z
- **Embedder:** `gemini` (`gemini-embedding-001`)
- **LLM:** `gemini` (`gemini-3.5-flash-lite`)
- **Dataset:** `testdata/eval.json` (22 questions) · `ASK_MIN_SCORE=0.30`

## Chunk Size Comparison (Overall)

| Chunk Size (runes) | Chunks | Hit-Rate@3 | Grounded Rate | Correct Refusal Rate | Avg Latency |
| ------------------ | ------ | ---------- | ------------- | -------------------- | ----------- |
| 500–800 (overlap 80) | 31 | 100.0% (16/16) | 93.8% (15/16) | 83.3% (5/6) | 10750 ms |
| 312–500 (overlap 50) | 50 | 100.0% (16/16) | 81.2% (13/16) | 100.0% (6/6) | 10608 ms |

## English vs Amharic Breakdown

| Chunk Size | Language | Hit-Rate@3 | Grounded Rate | Correct Refusal Rate |
| ---------- | -------- | ---------- | ------------- | -------------------- |
| 500–800 | English (`en`) | 100.0% (10/10) | 90.0% (9/10) | 80.0% (4/5) |
| 500–800 | Amharic (`am`) | 100.0% (6/6) | 100.0% (6/6) | 100.0% (1/1) |
| 312–500 | English (`en`) | 100.0% (10/10) | 90.0% (9/10) | 100.0% (5/5) |
| 312–500 | Amharic (`am`) | 100.0% (6/6) | 66.7% (4/6) | 100.0% (1/1) |

## Diagnostics (500–800 runes)

| Question ID | Lang | Status | Detail |
| ----------- | ---- | ------ | ------ |
| `eval_en_04` | `en` | `error` | llm completion: gemini returned status 503: {
  "error": {
    "code": 503,
    "message": "This model is currently experiencing high demand. Spikes in demand are usually temporary. Please try again later.",
    "status": "UNAVAILABLE"
  }
} |
| `eval_oos_03` | `en` | `error` | llm completion: gemini returned status 503: {
  "error": {
    "code": 503,
    "message": "This model is currently experiencing high demand. Spikes in demand are usually temporary. Please try again later.",
    "status": "UNAVAILABLE"
  }
} |

## Diagnostics (312–500 runes)

| Question ID | Lang | Status | Detail |
| ----------- | ---- | ------ | ------ |
| `eval_en_10` | `en` | `error` | llm completion: gemini returned status 503: {
  "error": {
    "code": 503,
    "message": "This model is currently experiencing high demand. Spikes in demand are usually temporary. Please try again later.",
    "status": "UNAVAILABLE"
  }
} |
| `eval_am_01` | `am` | `error` | llm completion: gemini returned status 503: {
  "error": {
    "code": 503,
    "message": "This model is currently experiencing high demand. Spikes in demand are usually temporary. Please try again later.",
    "status": "UNAVAILABLE"
  }
} |
| `eval_am_03` | `am` | `error` | llm completion: gemini returned status 503: {
  "error": {
    "code": 503,
    "message": "This model is currently experiencing high demand. Spikes in demand are usually temporary. Please try again later.",
    "status": "UNAVAILABLE"
  }
} |
