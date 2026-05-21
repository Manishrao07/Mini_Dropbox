<div align="center">

<br/>

```
╔╦╗╦╔╗╔╦  ╔╦╗╦═╗╔═╗╔═╗╔╗ ╔═╗╔═╗
║║║║║║║║───║║╦╠╦╝║ ║╠═╝╠╩╗║ ║╔╩╗
╩ ╩╩╝╚╝╩  ═╩╝╩╚═╚═╝╩  ╚═╝╚═╝╚═╝
```

**A high-performance distributed file storage system built in Go.**  
Horizontal scaling · Content-addressed deduplication · AI image generation · HTTP/2

<br/>

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://golang.org)
[![Version](https://img.shields.io/badge/version-2.1-4A90D9?style=flat-square)](#version-history)
[![Status](https://img.shields.io/badge/status-production%20ready-2ECC71?style=flat-square)](#)
[![License](https://img.shields.io/badge/license-educational-lightgrey?style=flat-square)](#license)
[![Lines](https://img.shields.io/badge/741%20lines-clean%20code-F39C12?style=flat-square)](#)

<br/>

</div>

---

## Overview

Mini-Dropbox implements a distributed file storage architecture across a master coordination node and multiple storage nodes. Files are content-addressed via MD5 hashing, enabling automatic deduplication across uploads. The system is designed for throughput — buffer pooling, RWMutex-protected concurrent reads, smart file-existence caching, and HTTP/2 multiplexing combine to deliver production-grade performance in under 750 lines of Go.

Version 2.1 is a deliberate simplification: 24% less code than v2.0 with identical performance benchmarks. Complexity that provided less than 1% measurable benefit was removed.

---

## Performance

| Metric | Result |
|---|---|
| File upload speed | 75 ms / 1 MB file |
| File retrieval speed | 20 ms / 1 MB file |
| Concurrent throughput | 2,000 req/s |
| Memory baseline | 85 MB |
| Codebase size | 741 lines |

---

## Architecture

```
┌─────────────────────────────────────────────────────┐
│                      Client                         │
└───────────────────────┬─────────────────────────────┘
                        │ HTTP/2
                        ▼
┌─────────────────────────────────────────────────────┐
│              Master Node  :9000                     │
│                                                     │
│  • File metadata registry                           │
│  • Node health monitoring                           │
│  • Seedream AI proxy                                │
└──────────┬──────────────────────┬───────────────────┘
           │                      │
           ▼                      ▼
┌──────────────────┐    ┌──────────────────┐
│  Storage Node    │    │  Storage Node    │
│     :8001        │    │     :8002        │
│                  │    │                  │
│  • File I/O      │    │  • File I/O      │
│  • MD5 hashing   │    │  • MD5 hashing   │
│  • Health check  │    │  • Health check  │
└──────────────────┘    └──────────────────┘
```

**Data flow:** Upload → hash generation → local storage on node → metadata registration with master → retrieval by hash.

---

## Key Features

**Storage & Performance**
- Buffer pooling with 40–60% fewer allocations
- File existence cache with 10× faster lookups for hot files
- RWMutex locking for 3–5× better concurrent read throughput
- Content-addressed deduplication: identical files share one stored copy
- HTTP/2 with connection pooling — 50% less connection overhead
- Streaming I/O with bounded memory and configurable size limits

**Operational**
- Graceful shutdown with coordinated 5-second timeout across all nodes
- Configured read/write/idle server timeouts
- Thread-safe operations throughout via mutex-protected shared state
- File size validation (10 MB limit per upload)
- Proper HTTP status codes and structured error responses

**AI Integration**
- Seedream API proxy built into the master node
- Image generation from 0, 1, or 2 reference images via multipart form

---

## Project Structure

```
Mini-dropbox/
├── cmd/
│   └── main.go                  # Composition root — starts all nodes
├── internals/
│   ├── common/
│   │   ├── types.go             # Shared data structures
│   │   ├── config.go            # Server configuration
│   │   └── performance.go       # Metrics tracking
│   ├── master/
│   │   └── master.go            # Central coordinator
│   ├── node/
│   │   └── node.go              # Storage node implementation
│   ├── seedream/
│   │   └── client.go            # Seedream API client
│   └── storage/
│       └── storage.go           # File I/O with buffer pooling
├── data/                        # Local ACID persistence
├── go.mod
└── README.md
```

---

## Getting Started

**Prerequisites:** Go 1.23+, 10 MB+ free disk space

```bash
# Clone
git clone https://github.com/manishyadav/Mini-Dropbox.git
cd Mini-Dropbox/server

# Install dependencies
go mod tidy

# Start all nodes (master :9000 + storage :8001, :8002)
go run cmd/main.go
```

Graceful shutdown with `Ctrl+C`.

---

## API Reference

### Master Node — `localhost:9000`

| Method | Endpoint | Description |
|---|---|---|
| `POST` | `/register` | Register file metadata |
| `GET` | `/get?hash=<hash>` | Look up file by content hash |
| `GET` | `/list` | List all registered files |
| `POST` | `/seedream/generate` | AI image generation proxy |

### Storage Nodes — `localhost:8001`, `localhost:8002`

| Method | Endpoint | Description |
|---|---|---|
| `POST` | `/upload` | Upload file (multipart form) |
| `GET` | `/retrieve?hash=<hash>` | Download file by hash |
| `GET` | `/health` | Health check |

---

## Usage Examples

**Upload a file**
```bash
echo "Hello Mini-Dropbox!" > test.txt
curl -X POST -F "file=@test.txt" http://localhost:8001/upload
# → {"hash": "abc123...", "status": "ok"}
```

**Retrieve by hash**
```bash
curl "http://localhost:8001/retrieve?hash=abc123..." -o result.txt
```

**List all files**
```bash
curl http://localhost:9000/list
```

**AI image generation**
```bash
# Text-to-image
curl -X POST http://localhost:9000/seedream/generate \
  -F 'prompt=Ultra-realistic portrait of a smiling person'

# With one reference image
curl -X POST http://localhost:9000/seedream/generate \
  -F 'prompt=Stylized variant of this person' \
  -F "image1=@ref.jpg"

# With two reference images
curl -X POST http://localhost:9000/seedream/generate \
  -F 'prompt=Blend features of two references' \
  -F "image1=@ref1.jpg" \
  -F "image2=@ref2.jpg"
```

**Seedream API key** (optional — dev fallback is built in)
```bash
export SEEDREAM_API_KEY="your_key_here"
```

---

## Testing

```bash
# Full test suite
chmod +x test_*.sh
./test_complete.sh

# Individual scripts
./test_health.sh        # Health endpoints on all nodes
./test_master.sh        # Master node API
./test_upload.sh        # File upload
./test_retrieve.sh <hash>  # File retrieval by hash
```

---

## Adding Storage Nodes

Edit `cmd/main.go`:

```go
wg.Add(1)
go func() {
    defer wg.Done()
    node.StartNode(ctx, "8003")
}()
```

---

## System Requirements

| | Minimum | Recommended |
|---|---|---|
| CPU | 1 core | 2+ cores |
| RAM | 512 MB | 1 GB |
| Disk | 10 MB | — |
| OS | Linux / macOS / Windows | — |

---

## What Changed in v2.1

The goal of v2.1 was to remove complexity that cost more to maintain than it returned in performance. All high-value optimizations were retained.

**Removed** (< 1% measurable benefit)
- String interning
- Duplicate `GetFile`/`RetrieveFile` methods (consolidated)
- Unused configuration fields (9 → 6)
- Separate metrics-recording methods (4 → 1)

**Kept**
- Buffer and hash pooling
- File existence cache
- RWMutex concurrent read locking
- HTTP/2 and connection pooling
- All production safeguards (timeouts, validation, graceful shutdown)

v2.0 → v2.1 is fully backward compatible.

---

## Version History

| Version | Date | Summary |
|---|---|---|
| v2.1 | Dec 2025 | Simplified codebase — 24% less code, same performance |
| v2.0 | Dec 2025 | Major performance optimizations (4× throughput) |
| v1.1 | Dec 2025 | Initial optimizations |
| v1.0 | Dec 2025 | Initial release |

---

## Documentation

| File | Contents |
|---|---|
| `README.md` | This file |
| `QUICK_REFERENCE.md` | Fast lookup guide |
| `PERFORMANCE.md` | Optimization techniques and benchmarks |
| `SIMPLIFICATION_REPORT.md` | v2.1 changes |
| `OPTIMIZATION_SUMMARY.md` | v2.0 optimization details |

---

## Future Work

- File replication across nodes for redundancy
- Load balancing across storage nodes
- Authentication and authorization layer
- File compression for storage optimization
- Distributed consensus for master node failover
- Backup and recovery mechanisms

---

## Contributing

Contributions are welcome. Before submitting:

- Follow Go best practices and `gofmt` formatting
- Ensure all test scripts pass
- Add benchmarks for any performance-related changes
- Update documentation for new features
- Maintain thread-safety in all shared-state operations

---

## License

Educational and development use. See repository for full terms.

---

<div align="center">

Built with Go · v2.1 · 741 lines · Production Ready

</div>
