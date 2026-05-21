package master

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mini-dropbox/internals/common"
	"mini-dropbox/internals/seedream"
	"net/http"
	"sync"
	"time"
)

type Master struct {
	Port  string
	Files map[string]*common.FileInfo
	Nodes map[string]*common.NodeInfo
	mutex sync.RWMutex
}

func StartMaster(ctx context.Context, port string) {

	master := &Master{
		Port:  port,
		Files: make(map[string]*common.FileInfo, 100), // Pre-allocate for efficiency
		Nodes: make(map[string]*common.NodeInfo, 10),
	}

	// Pre-register known nodes
	master.registerNode("8001")
	master.registerNode("8002")

	// Pre-populate leaf image that was already uploaded in tests for smooth visualization
	master.Files["0c50e8b5e7ef19c05321a3f6d9fdb2c0"] = &common.FileInfo{
		Hash:     "0c50e8b5e7ef19c05321a3f6d9fdb2c0",
		Name:     "leaf_image.jpg",
		Size:     17492,
		Replicas: []string{"8001"},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", master.handleDashboard)
	mux.HandleFunc("/register", master.handleRegister)
	mux.HandleFunc("/get", master.handleGet)
	mux.HandleFunc("/list", master.handleList)
	mux.HandleFunc("/seedream/generate", master.handleSeedreamGenerate)

	fmt.Printf("Starting master on port %s\n", port)

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      common.RequestLogger(port, "Master", mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go server.ListenAndServe()

	// Wait for context cancellation
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server.Shutdown(shutdownCtx)
}

func (m *Master) registerNode(address string) {
	m.mutex.Lock()
	m.Nodes[address] = &common.NodeInfo{
		Address: address,
		Status:  "active",
	}
	m.mutex.Unlock()
}

func (m *Master) handleRegister(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var fileInfo common.FileInfo

	if err := json.NewDecoder(r.Body).Decode(&fileInfo); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if err := fileInfo.Validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	m.mutex.Lock()
	m.Files[fileInfo.Hash] = &fileInfo
	m.mutex.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "File registered",
		"hash":    fileInfo.Hash,
	})
}

func (m *Master) handleGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	hash := r.URL.Query().Get("hash")

	if hash == "" {
		http.Error(w, "Hash parameter is required", http.StatusBadRequest)
		return
	}

	m.mutex.RLock()
	fileInfo, exists := m.Files[hash]
	m.mutex.RUnlock()

	if !exists {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(fileInfo)
}

func (m *Master) handleList(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	m.mutex.RLock()
	files := make([]*common.FileInfo, 0, len(m.Files))
	for _, file := range m.Files {
		files = append(files, file)
	}
	m.mutex.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(files)
}

// handleSeedreamGenerate:
// POST multipart/form-data with fields:
//   - prompt: string (required)
//   - image1: file (optional)
//   - image2: file (optional)
//
// Responds with JSON containing job_id/images as returned by Seedream.
func (m *Master) handleSeedreamGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}
	prompt := r.FormValue("prompt")
	if prompt == "" {
		http.Error(w, "prompt is required", http.StatusBadRequest)
		return
	}
	// Pre-allocate slice for images
	images := make([][]byte, 0, 2)
	// Use limited reader to prevent excessive memory usage
	for _, imageName := range []string{"image1", "image2"} {
		if f, _, err := r.FormFile(imageName); err == nil && f != nil {
			defer f.Close()
			// Limit to 10MB per image
			if b, readErr := io.ReadAll(io.LimitReader(f, 10<<20)); readErr == nil && len(b) > 0 {
				images = append(images, b)
			}
		}
	}
	ctx := r.Context()
	resp, err := seedream.GenerateImages(ctx, "", prompt, images)
	if err != nil {
		http.Error(w, fmt.Sprintf("generation failed: %v", err), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (m *Master) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(dashboardHTML))
}

const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Mini-Dropbox | Distributed Cloud Dashboard</title>
    <link href="https://fonts.googleapis.com/css2?family=Outfit:wght@300;400;500;600;700&display=swap" rel="stylesheet">
    <style>
        :root {
            --bg-color: #0b0f19;
            --card-bg: rgba(17, 24, 39, 0.7);
            --border-color: rgba(255, 255, 255, 0.08);
            --primary-gradient: linear-gradient(135deg, #6366f1, #a855f7);
            --primary-hover: linear-gradient(135deg, #4f46e5, #9333ea);
            --text-main: #f3f4f6;
            --text-muted: #9ca3af;
            --success: #10b981;
            --success-glow: rgba(16, 185, 129, 0.2);
            --accent: #f43f5e;
        }

        * {
            box-sizing: border-box;
            margin: 0;
            padding: 0;
        }

        body {
            font-family: 'Outfit', sans-serif;
            background-color: var(--bg-color);
            background-image: 
                radial-gradient(at 10% 20%, rgba(99, 102, 241, 0.15) 0px, transparent 50%),
                radial-gradient(at 90% 80%, rgba(168, 85, 247, 0.15) 0px, transparent 50%);
            color: var(--text-main);
            min-height: 100vh;
            display: flex;
            flex-direction: column;
            align-items: center;
            padding: 2rem 1rem;
            overflow-x: hidden;
        }

        header {
            width: 100%;
            max-width: 1100px;
            display: flex;
            justify-content: space-between;
            align-items: center;
            margin-bottom: 2.5rem;
            backdrop-filter: blur(12px);
            background: rgba(17, 24, 39, 0.4);
            border: 1px solid var(--border-color);
            padding: 1.25rem 2rem;
            border-radius: 20px;
            box-shadow: 0 8px 32px 0 rgba(0, 0, 0, 0.37);
        }

        .logo {
            font-size: 1.5rem;
            font-weight: 700;
            background: var(--primary-gradient);
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
            display: flex;
            align-items: center;
            gap: 0.5rem;
        }

        .owner-tag {
            font-size: 0.85rem;
            background: rgba(255, 255, 255, 0.05);
            padding: 0.4rem 1rem;
            border-radius: 30px;
            border: 1px solid rgba(255, 255, 255, 0.1);
            color: var(--text-muted);
            letter-spacing: 0.5px;
        }

        .owner-tag span {
            color: #a855f7;
            font-weight: 600;
        }

        .main-container {
            width: 100%;
            max-width: 1100px;
            display: grid;
            grid-template-columns: 1.2fr 1.8fr;
            gap: 2rem;
        }

        @media (max-width: 900px) {
            .main-container {
                grid-template-columns: 1fr;
            }
        }

        .card {
            background: var(--card-bg);
            backdrop-filter: blur(16px);
            border: 1px solid var(--border-color);
            border-radius: 24px;
            padding: 2rem;
            box-shadow: 0 8px 32px 0 rgba(0, 0, 0, 0.2);
            transition: transform 0.3s ease, box-shadow 0.3s ease;
        }

        .card:hover {
            box-shadow: 0 8px 32px 0 rgba(99, 102, 241, 0.05);
        }

        h2 {
            font-size: 1.25rem;
            font-weight: 600;
            margin-bottom: 1.5rem;
            display: flex;
            align-items: center;
            gap: 0.5rem;
        }

        /* Server Status Panel */
        .status-container {
            display: flex;
            flex-direction: column;
            gap: 1.25rem;
            margin-bottom: 2rem;
        }

        .node-status-bar {
            display: flex;
            align-items: center;
            justify-content: space-between;
            background: rgba(255, 255, 255, 0.02);
            padding: 1rem 1.25rem;
            border-radius: 16px;
            border: 1px solid rgba(255, 255, 255, 0.04);
        }

        .node-info {
            display: flex;
            flex-direction: column;
            gap: 0.25rem;
        }

        .node-name {
            font-weight: 600;
            font-size: 0.95rem;
        }

        .node-port {
            font-size: 0.8rem;
            color: var(--text-muted);
        }

        .status-indicator {
            display: flex;
            align-items: center;
            gap: 0.5rem;
            font-size: 0.85rem;
            font-weight: 500;
        }

        .status-pulse {
            width: 8px;
            height: 8px;
            border-radius: 50%;
            background: var(--success);
            box-shadow: 0 0 0 0 var(--success-glow);
            animation: pulse 1.8s infinite;
        }

        .status-pulse.offline {
            background: var(--accent);
            animation: none;
            box-shadow: none;
        }

        @keyframes pulse {
            0% {
                transform: scale(0.95);
                box-shadow: 0 0 0 0 rgba(16, 185, 129, 0.7);
            }
            70% {
                transform: scale(1);
                box-shadow: 0 0 0 6px rgba(16, 185, 129, 0);
            }
            100% {
                transform: scale(0.95);
                box-shadow: 0 0 0 0 rgba(16, 185, 129, 0);
            }
        }

        /* Upload Form styling */
        .upload-zone {
            border: 2px dashed rgba(255, 255, 255, 0.15);
            border-radius: 16px;
            padding: 2rem 1.5rem;
            text-align: center;
            cursor: pointer;
            transition: all 0.3s ease;
            background: rgba(255, 255, 255, 0.01);
            margin-bottom: 1.5rem;
            position: relative;
        }

        .upload-zone:hover, .upload-zone.dragover {
            border-color: #6366f1;
            background: rgba(99, 102, 241, 0.03);
        }

        .upload-icon {
            font-size: 2rem;
            margin-bottom: 1rem;
            display: block;
        }

        .upload-text {
            font-size: 0.9rem;
            color: var(--text-muted);
            margin-bottom: 0.5rem;
        }

        .upload-text span {
            color: #6366f1;
            font-weight: 500;
        }

        .upload-limit {
            font-size: 0.75rem;
            color: rgba(255, 255, 255, 0.3);
        }

        .node-select-container {
            display: flex;
            flex-direction: column;
            gap: 0.5rem;
            margin-bottom: 1.5rem;
        }

        .node-select-container label {
            font-size: 0.85rem;
            font-weight: 500;
            color: var(--text-muted);
        }

        .custom-select {
            background: #111827;
            border: 1px solid var(--border-color);
            color: var(--text-main);
            padding: 0.75rem 1rem;
            border-radius: 12px;
            outline: none;
            font-family: inherit;
            cursor: pointer;
            font-weight: 500;
        }

        .btn-upload {
            width: 100%;
            background: var(--primary-gradient);
            color: white;
            border: none;
            padding: 0.9rem;
            border-radius: 14px;
            font-family: inherit;
            font-weight: 600;
            font-size: 0.95rem;
            cursor: pointer;
            transition: all 0.3s ease;
            box-shadow: 0 4px 14px rgba(99, 102, 241, 0.3);
        }

        .btn-upload:hover {
            background: var(--primary-hover);
            transform: translateY(-1px);
            box-shadow: 0 6px 20px rgba(99, 102, 241, 0.4);
        }

        .btn-upload:active {
            transform: translateY(0);
        }

        .btn-upload:disabled {
            background: rgba(255, 255, 255, 0.05);
            color: rgba(255, 255, 255, 0.2);
            box-shadow: none;
            cursor: not-allowed;
        }

        /* File list */
        .files-table-container {
            overflow-x: auto;
            margin-top: 1rem;
        }

        table {
            width: 100%;
            border-collapse: collapse;
            text-align: left;
        }

        th {
            padding: 1rem;
            font-size: 0.8rem;
            font-weight: 600;
            color: var(--text-muted);
            border-bottom: 1px solid var(--border-color);
            text-transform: uppercase;
            letter-spacing: 0.5px;
        }

        td {
            padding: 1.25rem 1rem;
            font-size: 0.9rem;
            border-bottom: 1px solid rgba(255, 255, 255, 0.04);
            max-width: 200px;
            word-break: break-all;
        }

        .file-name-container {
            display: flex;
            align-items: center;
            gap: 0.75rem;
        }

        .file-icon {
            font-size: 1.25rem;
        }

        .file-meta {
            display: flex;
            flex-direction: column;
            gap: 0.15rem;
        }

        .file-name {
            font-weight: 600;
        }

        .file-hash {
            font-size: 0.75rem;
            color: rgba(255, 255, 255, 0.25);
            font-family: monospace;
        }

        .replica-badge {
            background: rgba(16, 185, 129, 0.1);
            color: var(--success);
            border: 1px solid rgba(16, 185, 129, 0.2);
            font-size: 0.75rem;
            font-weight: 600;
            padding: 0.25rem 0.5rem;
            border-radius: 30px;
            margin-right: 0.25rem;
            display: inline-block;
        }

        .btn-action {
            background: rgba(255, 255, 255, 0.05);
            border: 1px solid rgba(255, 255, 255, 0.08);
            color: var(--text-main);
            padding: 0.4rem 0.8rem;
            border-radius: 8px;
            font-size: 0.8rem;
            font-weight: 500;
            cursor: pointer;
            transition: all 0.2s ease;
            text-decoration: none;
            display: inline-flex;
            align-items: center;
            gap: 0.35rem;
        }

        .btn-action:hover {
            background: #6366f1;
            border-color: #6366f1;
        }

        .empty-state {
            display: flex;
            flex-direction: column;
            align-items: center;
            justify-content: center;
            padding: 4rem 2rem;
            color: var(--text-muted);
            gap: 1rem;
        }

        .empty-icon {
            font-size: 3rem;
            opacity: 0.3;
        }

        /* Toast notifications */
        .toast-container {
            position: fixed;
            bottom: 2rem;
            right: 2rem;
            display: flex;
            flex-direction: column;
            gap: 0.75rem;
            z-index: 1000;
        }

        .toast {
            background: rgba(17, 24, 39, 0.9);
            border: 1px solid var(--border-color);
            backdrop-filter: blur(12px);
            padding: 1rem 1.5rem;
            border-radius: 12px;
            box-shadow: 0 10px 25px rgba(0,0,0,0.5);
            display: flex;
            align-items: center;
            gap: 0.75rem;
            animation: slideIn 0.3s cubic-bezier(0.16, 1, 0.3, 1) forwards;
            color: var(--text-main);
            font-size: 0.9rem;
            font-weight: 500;
            min-width: 250px;
        }

        @keyframes slideIn {
            from {
                transform: translateX(100%) translateY(0);
                opacity: 0;
            }
            to {
                transform: translateX(0) translateY(0);
                opacity: 1;
            }
        }

        .toast.success {
            border-left: 4px solid var(--success);
        }

        .toast.error {
            border-left: 4px solid var(--accent);
        }
    </style>
</head>
<body>

    <header>
        <div class="logo">
            <span>🌐</span> Mini-Dropbox
        </div>
        <div class="owner-tag">
            Developer: <span>Manish Yadav</span>
        </div>
    </header>

    <div class="main-container">
        <!-- Sidebar Controls -->
        <div style="display: flex; flex-direction: column; gap: 2rem;">
            <!-- Status Card -->
            <div class="card">
                <h2><span>📡</span> Node Status</h2>
                <div class="status-container">
                    <div class="node-status-bar">
                        <div class="node-info">
                            <span class="node-name">Master Node</span>
                            <span class="node-port">Port 9000</span>
                        </div>
                        <div class="status-indicator">
                            <span class="status-pulse"></span>
                            Online
                        </div>
                    </div>
                    <div class="node-status-bar">
                        <div class="node-info">
                            <span class="node-name">Storage Node 1</span>
                            <span class="node-port">Port 8001</span>
                        </div>
                        <div class="status-indicator">
                            <span class="status-pulse" id="node-8001-pulse"></span>
                            <span id="node-8001-text">Online</span>
                        </div>
                    </div>
                    <div class="node-status-bar">
                        <div class="node-info">
                            <span class="node-name">Storage Node 2</span>
                            <span class="node-port">Port 8002</span>
                        </div>
                        <div class="status-indicator">
                            <span class="status-pulse" id="node-8002-pulse"></span>
                            <span id="node-8002-text">Online</span>
                        </div>
                    </div>
                </div>
            </div>

            <!-- Upload Card -->
            <div class="card">
                <h2><span>📤</span> Upload File</h2>
                <div class="node-select-container">
                    <label for="upload-node">Target Storage Node</label>
                    <select id="upload-node" class="custom-select">
                        <option value="8001">Storage Node 1 (Port 8001)</option>
                        <option value="8002">Storage Node 2 (Port 8002)</option>
                    </select>
                </div>
                
                <div class="upload-zone" id="drop-zone">
                    <span class="upload-icon">📁</span>
                    <p class="upload-text">Drag & drop your file or <span>browse</span></p>
                    <p class="upload-limit">Maximum size: 10 MB</p>
                    <input type="file" id="file-input" style="display: none;">
                </div>

                <div id="file-details" style="display: none; margin-bottom: 1.25rem; font-size: 0.85rem; background: rgba(255,255,255,0.02); padding: 0.75rem 1rem; border-radius: 10px; border: 1px solid rgba(255,255,255,0.04);">
                    <span style="font-weight: 600; color: #a855f7;">Selected:</span> <span id="selected-file-name" style="word-break: break-all;"></span>
                </div>

                <button class="btn-upload" id="btn-upload" disabled>Upload to Cluster</button>
            </div>
        </div>

        <!-- Main Explorer -->
        <div class="card" style="min-height: 500px; display: flex; flex-direction: column;">
            <h2><span>📦</span> Distributed Files Explorer</h2>
            
            <div id="explorer-view" style="flex: 1; display: flex; flex-direction: column;">
                <!-- Empty state shown when no files -->
                <div class="empty-state" id="empty-state">
                    <span class="empty-icon">📂</span>
                    <p>No files registered in the cluster yet.</p>
                    <span style="font-size: 0.8rem; color: rgba(255,255,255,0.2);">Try dragging and dropping a file to upload!</span>
                </div>

                <!-- Files table -->
                <div class="files-table-container" id="files-table-container" style="display: none;">
                    <table>
                        <thead>
                            <tr>
                                <th>File Name / Hash</th>
                                <th>Size</th>
                                <th>Storage Replicas</th>
                                <th>Action</th>
                            </tr>
                        </thead>
                        <tbody id="files-tbody">
                            <!-- Dynamic Content -->
                        </tbody>
                    </table>
                </div>
            </div>
        </div>
    </div>

    <div class="toast-container" id="toast-container"></div>

    <script>
        const API_MASTER = 'http://localhost:9000';
        let selectedFile = null;

        // Elements
        const dropZone = document.getElementById('drop-zone');
        const fileInput = document.getElementById('file-input');
        const btnUpload = document.getElementById('btn-upload');
        const fileDetails = document.getElementById('file-details');
        const selectedFileName = document.getElementById('selected-file-name');
        const uploadNodeSelect = document.getElementById('upload-node');
        const filesTbody = document.getElementById('files-tbody');
        const emptyState = document.getElementById('empty-state');
        const filesTableContainer = document.getElementById('files-table-container');

        // Initial Load
        window.addEventListener('DOMContentLoaded', () => {
            checkNodeHealth();
            fetchFilesList();
            setInterval(checkNodeHealth, 5000); // Polling node health
        });

        // Show Toast Notification
        function showToast(message, type = 'success') {
            const container = document.getElementById('toast-container');
            const toast = document.createElement('div');
            toast.className = 'toast ' + type;
            toast.innerHTML = '<span>' + (type === 'success' ? '✅' : '❌') + '</span><span>' + message + '</span>';
            container.appendChild(toast);
            setTimeout(() => {
                toast.style.animation = 'slideIn 0.3s reverse forwards';
                setTimeout(() => toast.remove(), 300);
            }, 3500);
        }

        // Check Health of Node 8001 and Node 8002
        async function checkNodeHealth() {
            const ports = ['8001', '8002'];
            for (const port of ports) {
                const pulse = document.getElementById('node-' + port + '-pulse');
                const text = document.getElementById('node-' + port + '-text');
                try {
                    const resp = await fetch('http://localhost:' + port + '/health', { method: 'GET' });
                    if (resp.ok) {
                        pulse.classList.remove('offline');
                        text.innerText = 'Online';
                    } else {
                        throw new Error();
                    }
                } catch (e) {
                    pulse.classList.add('offline');
                    text.innerText = 'Offline';
                }
            }
        }

        // Fetch Registered Files from Master
        async function fetchFilesList() {
            try {
                const resp = await fetch(API_MASTER + '/list');
                if (resp.ok) {
                    const files = await resp.json();
                    renderFiles(files);
                }
            } catch (e) {
                console.error("Failed to fetch files list", e);
            }
        }

        // Render Files List
        function renderFiles(files) {
            if (!files || files.length === 0) {
                emptyState.style.display = 'flex';
                filesTableContainer.style.display = 'none';
                return;
            }

            emptyState.style.display = 'none';
            filesTableContainer.style.display = 'block';
            filesTbody.innerHTML = '';

            files.forEach(file => {
                const tr = document.createElement('tr');
                
                // Format size
                let sizeStr = file.size + ' B';
                if (file.size > 1024 * 1024) {
                    sizeStr = (file.size / (1024 * 1024)).toFixed(2) + ' MB';
                } else if (file.size > 1024) {
                    sizeStr = (file.size / 1024).toFixed(2) + ' KB';
                }

                // Render Replicas
                let replicaBadges = '';
                if (file.replicas) {
                    file.replicas.forEach(node => {
                        replicaBadges += '<span class="replica-badge">Node ' + node + '</span>';
                    });
                }

                const fileIcon = getFileIcon(file.name);
                // We assume downloading from the first replica node available
                const downloadPort = (file.replicas && file.replicas.length > 0) ? file.replicas[0] : '8001';
                const downloadUrl = 'http://localhost:' + downloadPort + '/retrieve?hash=' + file.hash;

                tr.innerHTML = '<td>' +
                    '<div class="file-name-container">' +
                        '<span class="file-icon">' + fileIcon + '</span>' +
                        '<div class="file-meta">' +
                            '<span class="file-name" title="' + file.name + '">' + file.name + '</span>' +
                            '<span class="file-hash">' + file.hash + '</span>' +
                        '</div>' +
                    '</div>' +
                '</td>' +
                '<td>' + sizeStr + '</td>' +
                '<td>' + replicaBadges + '</td>' +
                '<td>' +
                    '<a href="' + downloadUrl + '" class="btn-action" target="_blank" download="' + file.name + '">' +
                        '<span>📥</span> Download' +
                    '</a>' +
                '</td>';
                filesTbody.appendChild(tr);
            });
        }

        function getFileIcon(filename) {
            const ext = filename.split('.').pop().toLowerCase();
            if (['jpg', 'jpeg', 'png', 'gif', 'svg', 'webp'].includes(ext)) return '🖼️';
            if (['mp3', 'wav', 'ogg'].includes(ext)) return '🎵';
            if (['mp4', 'mkv', 'avi'].includes(ext)) return '🎥';
            if (['pdf'].includes(ext)) return '📄';
            if (['zip', 'rar', 'tar', 'gz'].includes(ext)) return '📦';
            return '📄';
        }

        // Drag & Drop event listeners
        dropZone.addEventListener('click', () => fileInput.click());
        
        fileInput.addEventListener('change', (e) => {
            if (e.target.files.length > 0) {
                handleFileSelection(e.target.files[0]);
            }
        });

        dropZone.addEventListener('dragover', (e) => {
            e.preventDefault();
            dropZone.classList.add('dragover');
        });

        dropZone.addEventListener('dragleave', () => {
            dropZone.classList.remove('dragover');
        });

        dropZone.addEventListener('drop', (e) => {
            e.preventDefault();
            dropZone.classList.remove('dragover');
            if (e.dataTransfer.files.length > 0) {
                handleFileSelection(e.dataTransfer.files[0]);
            }
        });

        function handleFileSelection(file) {
            if (file.size > 10 * 1024 * 1024) {
                showToast("File size exceeds 10 MB limit!", "error");
                resetUploadSelection();
                return;
            }
            selectedFile = file;
            selectedFileName.innerText = file.name + ' (' + (file.size / 1024).toFixed(1) + ' KB)';
            fileDetails.style.display = 'block';
            btnUpload.disabled = false;
        }

        function resetUploadSelection() {
            selectedFile = null;
            fileDetails.style.display = 'none';
            btnUpload.disabled = true;
            fileInput.value = '';
        }

        // Upload Button handler
        btnUpload.addEventListener('click', async () => {
            if (!selectedFile) return;

            const targetPort = uploadNodeSelect.value;
            const formData = new FormData();
            formData.append('file', selectedFile);

            btnUpload.disabled = true;
            btnUpload.innerText = 'Uploading...';

            try {
                // 1. Upload to selected Storage Node
                const uploadResp = await fetch('http://localhost:' + targetPort + '/upload', {
                    method: 'POST',
                    body: formData
                });

                if (!uploadResp.ok) throw new Error("Upload to node failed");
                const uploadData = await uploadResp.json();

                // 2. Register metadata with Master
                const regResp = await fetch(API_MASTER + '/register', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        hash: uploadData.hash,
                        name: selectedFile.name,
                        size: uploadData.size,
                        replicas: [targetPort]
                    })
                });

                if (!regResp.ok) throw new Error("Metadata registration failed");

                showToast('"' + selectedFile.name + '" successfully uploaded and registered!');
                resetUploadSelection();
                fetchFilesList();
            } catch (e) {
                console.error(e);
                showToast(e.message || "Failed to process file upload", "error");
                btnUpload.disabled = false;
            } finally {
                btnUpload.innerText = 'Upload to Cluster';
            }
        });
    </script>
</body>
</html>`

