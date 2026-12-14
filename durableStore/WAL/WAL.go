package WAL

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type WAL struct {
	path      string
	file      *os.File
	walHeader WALHeader
}

type WALHeader struct {
	Magic         string `json:"magic"`
	Version       uint8  `json:"version"`
	CheckpointLSN uint64 `json:"checkpoint_lsn"`
	Encoding      string `json:"encoding"`
}

func (w *WAL) CheckpointLSN() uint64 {
	return w.walHeader.CheckpointLSN
}

// New creates a new WAL instance, opening the specified file for reading and writing.
// If such file doenst exist create a new one. If the file is empty, write a new WAL header. If the file is not empty, read the WAL header and validate it.
func New(path string) (*WAL, error) {
	dir := filepath.Dir(path)
	if dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create wal directory: %w", err)
		}
	}

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open wal file: %w", err)
	}

	wal := &WAL{
		path: path,
		file: file,
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("stat wal file: %w", err)
	}

	if info.Size() == 0 {
		wal.walHeader = WALHeader{Magic: "GRANITEWAL", Version: 1, CheckpointLSN: 0, Encoding: "json"}
		headerBytes, err := json.Marshal(wal.walHeader)
		if err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("marshal wal header: %w", err)
		}
		if _, err := file.Write(append(headerBytes, '\n')); err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("write wal header: %w", err)
		}
		if err := file.Sync(); err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("sync wal header: %w", err)
		}
		return wal, nil
	}

	if _, err := file.Seek(0, 0); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("seek wal file: %w", err)
	}

	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		_ = file.Close()
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("read wal header: %w", err)
		}
		return nil, fmt.Errorf("read wal header: empty file")
	}
	if err := scanner.Err(); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("scan wal header: %w", err)
	}

	if err := json.Unmarshal(scanner.Bytes(), &wal.walHeader); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("unmarshal wal header: %w", err)
	}
	if wal.walHeader.Version == 0 {
		_ = file.Close()
		return nil, fmt.Errorf("invalid wal version: %d", wal.walHeader.Version)
	}

	return wal, nil
}

// Close closes the WAL file. It is safe to call Close multiple times.
func (w *WAL) Close() error {
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *WAL) Append(entry Action) error {
	if w.file == nil {
		return fmt.Errorf("wal file is closed")
	}

	if _, err := w.file.Seek(0, io.SeekEnd); err != nil {
		return fmt.Errorf("seek wal end: %w", err)
	}

	line, err := entry.ToBytes()
	if err != nil {
		return fmt.Errorf("convert entry to bytes: %w", err)
	}
	line = append(line, '\n')

	if _, err := w.file.Write(line); err != nil {
		return fmt.Errorf("append wal entry: %w", err)
	}

	if err := w.file.Sync(); err != nil {
		return fmt.Errorf("sync wal append: %w", err)
	}

	return nil
}

func (w *WAL) RemoveLastRecord() error {
	if w.file == nil {
		return fmt.Errorf("wal file is closed")
	}

	data, err := os.ReadFile(w.path)
	if err != nil {
		return fmt.Errorf("read wal file: %w", err)
	}

	trimmed := bytes.TrimRight(data, "\r\n")
	if len(trimmed) == 0 {
		return nil
	}

	headerEnd := bytes.IndexByte(trimmed, '\n')
	if headerEnd < 0 {
		return fmt.Errorf("wal header is missing newline")
	}

	body := trimmed[headerEnd+1:]
	if len(body) == 0 {
		return nil
	}

	lastNewline := bytes.LastIndexByte(body, '\n')
	if lastNewline < 0 {
		return w.rewriteAtomic(w.walHeader, nil)
	}

	body = body[:lastNewline+1]
	if err := w.rewriteAtomic(w.walHeader, body); err != nil {
		return fmt.Errorf("rewrite wal after removing last record: %w", err)
	}
	return nil
}

func (w *WAL) rewriteAtomic(header WALHeader, body []byte) error {
	dir := filepath.Dir(w.path)
	tmp, err := os.CreateTemp(dir, ".wal-*")
	if err != nil {
		return fmt.Errorf("create wal temp file: %w", err)
	}
	tmpName := tmp.Name()
	success := false
	defer func() {
		if success {
			return
		}
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()

	headerBytes, err := json.Marshal(header)
	if err != nil {
		return fmt.Errorf("marshal wal header: %w", err)
	}

	if _, err := tmp.Write(append(headerBytes, '\n')); err != nil {
		return fmt.Errorf("write wal temp header: %w", err)
	}
	if len(body) > 0 {
		if _, err := tmp.Write(body); err != nil {
			return fmt.Errorf("write wal temp body: %w", err)
		}
	}

	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync wal temp file: %w", err)
	}

	if err := os.Rename(tmpName, w.path); err != nil {
		return fmt.Errorf("replace wal file: %w", err)
	}

	if dirHandle, err := os.Open(dir); err == nil {
		_ = dirHandle.Sync()
		_ = dirHandle.Close()
	}

	newFile, err := os.OpenFile(w.path, os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("reopen wal file: %w", err)
	}

	oldFile := w.file
	w.file = newFile
	w.walHeader = header

	if oldFile != nil {
		_ = oldFile.Close()
	}

	success = true
	return nil
}

// ClearBeforeCheckpoint clears all WAL entries before the current checkpoint LSN.
// This is useful for truncating the WAL file and freeing up disk space.
func (w *WAL) ClearBeforeCheckpoint() error {
	if w.file == nil {
		return fmt.Errorf("wal file is closed")
	}

	records, err := w.ReadAllAfterCheckpoint()
	if err != nil {
		return fmt.Errorf("read wal records after checkpoint: %w", err)
	}

	var body bytes.Buffer
	for _, record := range records {
		line := bytes.TrimSpace(record.Raw)
		if len(line) == 0 {
			continue
		}
		body.Write(line)
		body.WriteByte('\n')
	}

	if err := w.rewriteAtomic(w.walHeader, body.Bytes()); err != nil {
		return fmt.Errorf("rewrite wal after checkpoint: %w", err)
	}

	return nil
}

func (w *WAL) Clear() error {
	if w.file == nil {
		return fmt.Errorf("wal file is closed")
	}

	header := w.walHeader
	header.CheckpointLSN = 0
	if err := w.rewriteAtomic(header, nil); err != nil {
		return fmt.Errorf("rewrite wal clear: %w", err)
	}

	return nil
}

func (w *WAL) Checkpoint(lsn uint64) error {
	if w.file == nil {
		return fmt.Errorf("wal file is closed")
	}

	if lsn < w.walHeader.CheckpointLSN {
		return fmt.Errorf("checkpoint lsn cannot move backwards: current=%d new=%d", w.walHeader.CheckpointLSN, lsn)
	}

	data, err := os.ReadFile(w.path)
	if err != nil {
		return fmt.Errorf("read wal file: %w", err)
	}

	reader := bufio.NewReader(bytes.NewReader(data))
	headerLine, err := reader.ReadBytes('\n')
	if err != nil && err != io.EOF {
		return fmt.Errorf("read wal header: %w", err)
	}
	headerLine = bytes.TrimSpace(headerLine)
	if len(headerLine) == 0 {
		return fmt.Errorf("wal header is empty")
	}

	body, err := io.ReadAll(reader)
	if err != nil {
		return fmt.Errorf("read wal body: %w", err)
	}

	var header WALHeader
	if err := json.Unmarshal(headerLine, &header); err != nil {
		return fmt.Errorf("unmarshal wal header: %w", err)
	}
	if header.Version == 0 {
		return fmt.Errorf("invalid wal version: %d", header.Version)
	}
	header.CheckpointLSN = lsn
	if err := w.rewriteAtomic(header, body); err != nil {
		return fmt.Errorf("rewrite wal checkpoint: %w", err)
	}

	return nil
}

func (w *WAL) ReadAllAfterCheckpoint() ([]Record, error) {
	return w.readAll(true)
}

func (w *WAL) ReadAll() ([]Record, error) {
	return w.readAll(false)
}

func (w *WAL) readAll(afterCheckpoint bool) ([]Record, error) {
	if w.path == "" {
		return nil, fmt.Errorf("wal path is empty")
	}

	data, err := os.ReadFile(w.path)
	if err != nil {
		return nil, fmt.Errorf("read wal file: %w", err)
	}

	reader := bufio.NewReader(bytes.NewReader(data))

	headerLine, err := reader.ReadBytes('\n')
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("read wal header: %w", err)
	}
	headerLine = bytes.TrimSpace(headerLine)
	if len(headerLine) == 0 {
		return nil, fmt.Errorf("wal header is empty")
	}

	var header WALHeader
	if err := json.Unmarshal(headerLine, &header); err != nil {
		return nil, fmt.Errorf("unmarshal wal header: %w", err)
	}
	if header.Version == 0 {
		return nil, fmt.Errorf("invalid wal version: %d", header.Version)
	}

	type walRecordLine struct {
		LSN  uint64     `json:"lsn"`
		Type ActionKind `json:"type"`
	}

	var records []Record
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) == 0 {
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				return nil, fmt.Errorf("read wal entry: %w", readErr)
			}
			continue
		}

		var parsed walRecordLine
		if err := json.Unmarshal(line, &parsed); err != nil {
			if readErr == io.EOF {
				break
			}
			return nil, fmt.Errorf("unmarshal wal entry: %w", err)
		}

		if !afterCheckpoint || parsed.LSN > header.CheckpointLSN {
			raw := make([]byte, len(bytes.TrimSpace(line)))
			copy(raw, bytes.TrimSpace(line))
			records = append(records, Record{
				LSN:  parsed.LSN,
				Type: parsed.Type,
				Raw:  raw,
			})
		}

		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, fmt.Errorf("read wal entry: %w", readErr)
		}
	}

	return records, nil
}

func (w *WAL) BeginTransaction(lsn uint64) error {
	action := &BeginTransactionAction{
		ActionHeader: ActionHeader{LSN: lsn, Type: ActionBeginTransaction},
	}
	if err := w.Append(action); err != nil {
		return fmt.Errorf("append begin transaction action: %w", err)
	}
	return nil
}

func (w *WAL) CommitTransaction(lsn uint64) error {
	action := &CommitTransactionAction{
		ActionHeader: ActionHeader{LSN: lsn, Type: ActionCommitTransaction},
	}
	if err := w.Append(action); err != nil {
		return fmt.Errorf("append commit transaction action: %w", err)
	}
	return nil
}
