// crash-service runs midsave crash tests over HTTP, so a Jira app can ask
// "is this code crash-safe?" and get the answer back as JSON.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// sample is one built-in demo program the service knows how to test.
type sample struct {
	App   string // program to crash
	Check string // program that checks the data
	Data  string // file the program writes
}

// samples are the only programs this service will run (safe: no outside code yet).
var samples = map[string]sample{
	"safe-writer": {App: "writer", Check: "check", Data: "data.txt"},
	"torn-writer": {App: "badwriter", Check: "check", Data: "data.txt"},
}

// request is what the Jira app sends us.
type request struct {
	Sample string `json:"sample"`
	Runs   int    `json:"runs"`
	Seed   int64  `json:"seed"`
}

func main() {
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	http.HandleFunc("/crashtest", crashTest)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Println("crash-service listening on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func crashTest(w http.ResponseWriter, r *http.Request) {
	// 1. only POST, and only callers who know the secret key
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	if key := os.Getenv("API_KEY"); key != "" && r.Header.Get("X-Api-Key") != key {
		http.Error(w, "wrong key", http.StatusUnauthorized)
		return
	}

	// 2. read the request and check it
	var req request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	s, ok := samples[req.Sample]
	if !ok {
		http.Error(w, "unknown sample", http.StatusBadRequest)
		return
	}
	if req.Runs < 1 || req.Runs > 50 {
		req.Runs = 20
	}
	if req.Seed == 0 {
		req.Seed = time.Now().UnixNano()
	}

	// 3. run midsave in its own empty folder, so runs never mix
	dir, err := os.MkdirTemp("", "run-*")
	if err != nil {
		http.Error(w, "could not make folder", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(dir)

	bin := os.Getenv("BIN_DIR")
	if bin == "" {
		bin = "./bin"
	}
	bin, _ = filepath.Abs(bin)

	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(bin, "midsave"),
		"--app", filepath.Join(bin, s.App),
		"--check", filepath.Join(bin, s.Check),
		"--clean", s.Data,
		"--runs", itoa(int64(req.Runs)),
		"--seed", itoa(req.Seed),
		"--json")
	cmd.Dir = dir
	out, err := cmd.Output()

	// midsave exits with 1 when data broke: that is a normal result, not a failure
	var exitErr *exec.ExitError
	if err != nil && !(errors.As(err, &exitErr) && exitErr.ExitCode() == 1) {
		http.Error(w, "crash test failed to run: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 4. send midsave's JSON straight back
	w.Header().Set("Content-Type", "application/json")
	w.Write(out)
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
