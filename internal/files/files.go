/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package files

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/miguellzzz72-source/tract/model"
)

// StoreFunc defines the function signature for storing transactions.
type StoreFunc func(ctx context.Context, uploadID string, txn model.ExternalTransaction) error

// ErrUnsupportedFileType marks a file the loader cannot parse. It is a client
// error — the caller chose the file — so the HTTP layer must answer 4xx and not
// report it as a server failure the operator should investigate.
var ErrUnsupportedFileType = errors.New("unsupported file type")

// ErrInvalidFileFormat marks a file whose contents do not match the expected
// shape: a missing required column, a wrong field count, JSON that is not an
// array of transactions. Also a client error, and also easy to misreport as a
// server fault.
var ErrInvalidFileFormat = errors.New("invalid file format")

// IsClientError reports whether an upload failure is the caller's to fix.
// Everything else is ours, and the distinction decides 4xx versus 5xx.
func IsClientError(err error) bool {
	return errors.Is(err, ErrUnsupportedFileType) || errors.Is(err, ErrInvalidFileFormat)
}

// Configuration constants for performance tuning
const (
	DefaultBatchSize     = 500
	DefaultWorkerCount   = 4
	DefaultBufferSize    = 64 * 1024 // 64KB buffer
	DefaultChannelSize   = 1000
	ContextCheckInterval = 100
)

// UploadExternalData handles the process of uploading external data by detecting file type, parsing, and storing it.
// Parameters:
// - ctx: The context for controlling execution.
// - source: The source of the external data.
// - reader: An io.Reader for reading the data.
// - filename: The name of the file being uploaded.
// - store: The callback function to store processed transactions.
// Returns:
// - string: The ID of the upload.
// - int: The total number of records processed.
// - error: If any step of the process fails.
func UploadExternalData(ctx context.Context, source string, reader io.Reader, filename string, store StoreFunc) (string, int, error) {
	uploadID := model.GenerateUUIDWithSuffix("upload")

	// Use buffered reader for better I/O performance
	bufferedReader := bufio.NewReaderSize(reader, DefaultBufferSize)

	tempFile, err := createAndPopulateTempFile(filename, bufferedReader)
	if err != nil {
		return "", 0, err
	}
	defer cleanupTempFile(tempFile)

	fileType, err := detectFileTypeFromTempFile(tempFile, filename)
	if err != nil {
		return "", 0, err
	}

	total, err := parseAndStoreData(ctx, uploadID, source, tempFile, fileType, store)
	if err != nil {
		return "", 0, err
	}

	return uploadID, total, nil
}

func createAndPopulateTempFile(filename string, reader io.Reader) (*os.File, error) {
	tempFile, err := createTempFile(filename)
	if err != nil {
		return nil, fmt.Errorf("error creating temporary file: %w", err)
	}

	// Use buffered writer for faster writes
	writer := bufio.NewWriterSize(tempFile, DefaultBufferSize)
	if _, err := io.Copy(writer, reader); err != nil {
		return nil, fmt.Errorf("error copying upload data: %w", err)
	}

	if err := writer.Flush(); err != nil {
		return nil, fmt.Errorf("error flushing temporary file: %w", err)
	}

	if _, err := tempFile.Seek(0, 0); err != nil {
		return nil, fmt.Errorf("error seeking temporary file: %w", err)
	}

	return tempFile, nil
}

func detectFileTypeFromTempFile(tempFile *os.File, filename string) (string, error) {
	header := make([]byte, 512)
	if _, err := tempFile.Read(header); err != nil && err != io.EOF {
		return "", fmt.Errorf("error reading file header: %w", err)
	}

	fileType, err := DetectFileType(header, filename)
	if err != nil {
		return "", fmt.Errorf("error detecting file type: %w", err)
	}

	if _, err := tempFile.Seek(0, 0); err != nil {
		return "", fmt.Errorf("error seeking temporary file: %w", err)
	}

	return fileType, nil
}

func parseAndStoreData(ctx context.Context, uploadID, source string, reader io.Reader, fileType string, store StoreFunc) (int, error) {
	switch fileType {
	case "text/csv", "text/csv; charset=utf-8":
		return ProcessCSV(ctx, uploadID, source, reader, store)
	case "application/json":
		return ProcessJSON(ctx, uploadID, source, reader, store)
	default:
		return 0, fmt.Errorf("%w: %s", ErrUnsupportedFileType, fileType)
	}
}

func createTempFile(originalFilename string) (*os.File, error) {
	tempDir := filepath.Join(os.TempDir(), "tract_uploads")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return nil, fmt.Errorf("error creating temporary directory: %w", err)
	}

	prefix := fmt.Sprintf("%s_", filepath.Base(originalFilename))
	tempFile, err := os.CreateTemp(tempDir, prefix)
	if err != nil {
		return nil, fmt.Errorf("error creating temporary file: %w", err)
	}

	return tempFile, nil
}

func cleanupTempFile(file *os.File) {
	if file != nil {
		filename := file.Name()
		if err := file.Close(); err != nil {
			logrus.Errorf("Error closing temporary file %s: %v", filename, err)
		}
		if err := os.Remove(filename); err != nil {
			logrus.Errorf("Error removing temporary file %s: %v", filename, err)
		}
	}
}

func DetectFileType(data []byte, filename string) (string, error) {
	if mimeType := DetectByExtension(filename); mimeType != "" {
		return mimeType, nil
	}
	return DetectByContent(data)
}

func DetectByExtension(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))

	// The formats the loader understands are decided by extension, not by the
	// operating system. mime.TypeByExtension reads the Windows registry, where
	// .csv is registered as application/vnd.ms-excel — so trusting it made the
	// same bank statement upload cleanly on Linux and fail on Windows.
	switch ext {
	case ".csv":
		return "text/csv"
	case ".json":
		return "application/json"
	}
	return mime.TypeByExtension(ext)
}

func DetectByContent(data []byte) (string, error) {
	mimeType := http.DetectContentType(data)

	switch mimeType {
	case "application/octet-stream", "text/plain":
		return AnalyzeTextContent(data)
	case "text/csv; charset=utf-8":
		return "text/csv", nil
	default:
		return mimeType, nil
	}
}

func AnalyzeTextContent(data []byte) (string, error) {
	if LooksLikeCSV(data) {
		return "text/csv", nil
	}
	if json.Valid(data) {
		return "application/json", nil
	}
	return "text/plain", nil
}

func LooksLikeCSV(data []byte) bool {
	lines := bytes.Split(data, []byte("\n"))
	if len(lines) < 2 {
		return false
	}

	fields := bytes.Count(lines[0], []byte(",")) + 1
	// Only check first few lines for performance
	maxLinesToCheck := 5
	if len(lines) < maxLinesToCheck {
		maxLinesToCheck = len(lines)
	}

	for _, line := range lines[1:maxLinesToCheck] {
		if len(line) == 0 {
			continue
		}
		if bytes.Count(line, []byte(","))+1 != fields {
			return false
		}
	}

	return fields > 1
}

// ProcessCSV now uses parallel processing with workers
func ProcessCSV(ctx context.Context, uploadID, source string, reader io.Reader, store StoreFunc) (int, error) {
	bufferedReader := bufio.NewReaderSize(reader, DefaultBufferSize)
	csvReader := csv.NewReader(bufferedReader)
	csvReader.ReuseRecord = true // Reuse slice to reduce allocations

	headers, err := csvReader.Read()
	if err != nil {
		return 0, fmt.Errorf("%w: reading CSV headers: %w", ErrInvalidFileFormat, err)
	}

	// Make a copy of headers since ReuseRecord is enabled
	headersCopy := make([]string, len(headers))
	copy(headersCopy, headers)

	columnMap, err := createColumnMap(headersCopy)
	if err != nil {
		return 0, err
	}

	return processCSVRowsParallel(ctx, uploadID, source, csvReader, columnMap, store)
}

// Parallel CSV processing with worker pool
func processCSVRowsParallel(ctx context.Context, uploadID, source string, csvReader *csv.Reader, columnMap map[string]int, store StoreFunc) (int, error) {
	workerCount := runtime.NumCPU()
	if workerCount > DefaultWorkerCount {
		workerCount = DefaultWorkerCount
	}

	rowChan := make(chan []string, DefaultChannelSize)
	errChan := make(chan error, workerCount)
	var wg sync.WaitGroup
	totalCount := int64(0)
	var countMu sync.Mutex

	// Start workers
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			processWorker(ctx, uploadID, source, rowChan, columnMap, store, &totalCount, &countMu, errChan)
		}()
	}

	// Read CSV rows and send to workers
	go func() {
		rowNum := 1
		for {
			record, err := csvReader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				errChan <- fmt.Errorf("%w: row %d: %v", ErrInvalidFileFormat, rowNum, err)
				continue
			}

			rowNum++

			// Make a copy since csvReader.ReuseRecord is true
			recordCopy := make([]string, len(record))
			copy(recordCopy, record)

			select {
			case <-ctx.Done():
				close(rowChan)
				return
			case rowChan <- recordCopy:
			}
		}
		close(rowChan)
	}()

	// Wait for workers to finish
	wg.Wait()
	close(errChan)

	// Collect errors
	var errs []error
	for err := range errChan {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		return int(totalCount), fmt.Errorf("%w: %d rows could not be read: %v",
			ErrInvalidFileFormat, len(errs), errs)
	}

	return int(totalCount), nil
}

func processWorker(ctx context.Context, uploadID, source string, rowChan <-chan []string, columnMap map[string]int, store StoreFunc, totalCount *int64, countMu *sync.Mutex, errChan chan<- error) {
	batch := make([]model.ExternalTransaction, 0, DefaultBatchSize)
	processCount := 0

	for record := range rowChan {
		select {
		case <-ctx.Done():
			return
		default:
		}

		externalTxn, err := parseExternalTransaction(record, columnMap, source)
		if err != nil {
			errChan <- err
			continue
		}

		batch = append(batch, externalTxn)

		// Process batch when full
		if len(batch) >= DefaultBatchSize {
			if err := storeBatch(ctx, uploadID, batch, store); err != nil {
				errChan <- err
			} else {
				countMu.Lock()
				*totalCount += int64(len(batch))
				countMu.Unlock()
			}
			batch = batch[:0] // Reset batch
		}

		processCount++
		if processCount%ContextCheckInterval == 0 {
			select {
			case <-ctx.Done():
				return
			default:
			}
		}
	}

	// Process remaining items in batch
	if len(batch) > 0 {
		if err := storeBatch(ctx, uploadID, batch, store); err != nil {
			errChan <- err
		} else {
			countMu.Lock()
			*totalCount += int64(len(batch))
			countMu.Unlock()
		}
	}
}

func storeBatch(ctx context.Context, uploadID string, batch []model.ExternalTransaction, store StoreFunc) error {
	for _, txn := range batch {
		if err := store(ctx, uploadID, txn); err != nil {
			return err
		}
	}
	return nil
}

func createColumnMap(headers []string) (map[string]int, error) {
	requiredColumns := []string{"ID", "Amount", "Date"}
	columnMap := make(map[string]int, len(headers))

	for i, header := range headers {
		normalized := strings.ToLower(strings.TrimSpace(header))
		columnMap[normalized] = i
	}

	for _, col := range requiredColumns {
		if _, exists := columnMap[strings.ToLower(col)]; !exists {
			return nil, fmt.Errorf("%w: required column %q not found", ErrInvalidFileFormat, col)
		}
	}

	return columnMap, nil
}

func parseExternalTransaction(record []string, columnMap map[string]int, source string) (model.ExternalTransaction, error) {
	if len(record) != len(columnMap) {
		return model.ExternalTransaction{}, fmt.Errorf("%w: incorrect number of fields in record", ErrInvalidFileFormat)
	}

	id, err := getRequiredField(record, columnMap, "id")
	if err != nil {
		return model.ExternalTransaction{}, err
	}

	amountStr, err := getRequiredField(record, columnMap, "amount")
	if err != nil {
		return model.ExternalTransaction{}, err
	}

	currency, err := getRequiredField(record, columnMap, "currency")
	if err != nil {
		return model.ExternalTransaction{}, err
	}

	amount := parseFloat(amountStr)

	reference, err := getRequiredField(record, columnMap, "reference")
	if err != nil {
		return model.ExternalTransaction{}, err
	}

	description, err := getRequiredField(record, columnMap, "description")
	if err != nil {
		return model.ExternalTransaction{}, err
	}

	dateStr, err := getRequiredField(record, columnMap, "date")
	if err != nil {
		return model.ExternalTransaction{}, err
	}
	date := parseTime(dateStr)

	return model.ExternalTransaction{
		ID:          id,
		Amount:      amount,
		Currency:    currency,
		Reference:   reference,
		Description: description,
		Date:        date,
		Source:      source,
	}, nil
}

func getRequiredField(record []string, columnMap map[string]int, field string) (string, error) {
	if index, exists := columnMap[field]; exists && index < len(record) {
		value := strings.TrimSpace(record[index])
		if value == "" {
			return "", fmt.Errorf("%w: required field %q is empty", ErrInvalidFileFormat, field)
		}
		return value, nil
	}
	return "", fmt.Errorf("%w: required field %q not found in record", ErrInvalidFileFormat, field)
}

// ProcessJSON streams a JSON array of external transactions, decoding and
// storing one element at a time so memory use stays constant regardless of
// file size (the previous implementation decoded the entire array into a
// slice first, an unbounded allocation driven by the uploaded file).
func ProcessJSON(ctx context.Context, uploadID, source string, reader io.Reader, store StoreFunc) (int, error) {
	bufferedReader := bufio.NewReaderSize(reader, DefaultBufferSize)
	decoder := json.NewDecoder(bufferedReader)

	// Expect the payload to be a JSON array; read the opening '['.
	tok, err := decoder.Token()
	if err != nil {
		return 0, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return 0, fmt.Errorf("%w: expected a JSON array of transactions", ErrInvalidFileFormat)
	}

	total := 0
	for decoder.More() {
		var txn model.ExternalTransaction
		if err := decoder.Decode(&txn); err != nil {
			return total, err
		}
		txn.Source = source
		if err := store(ctx, uploadID, txn); err != nil {
			return total, err
		}
		total++

		// Check context periodically.
		if total%ContextCheckInterval == 0 {
			select {
			case <-ctx.Done():
				return total, ctx.Err()
			default:
			}
		}
	}

	return total, nil
}

func parseFloat(s string) float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
