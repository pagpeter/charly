package charly

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Builder creates .chlz archives from transactions.
type Builder struct {
	transactions []Transaction
}

// NewBuilder creates an empty Builder.
func NewBuilder() *Builder {
	return &Builder{}
}

// Add appends a transaction to the builder.
func (b *Builder) Add(txn Transaction) *Builder {
	b.transactions = append(b.transactions, txn)
	return b
}

// Build writes the .chlz archive to w.
func (b *Builder) Build(w io.Writer) error {
	zw := zip.NewWriter(w)

	for i, txn := range b.transactions {
		metaJSON, err := json.Marshal(txn.Meta)
		if err != nil {
			return fmt.Errorf("transaction %d: marshal meta: %w", i, err)
		}

		f, err := zw.Create(fmt.Sprintf("%d-meta.json", i))
		if err != nil {
			return fmt.Errorf("transaction %d: create meta: %w", i, err)
		}
		if _, err := f.Write(metaJSON); err != nil {
			return fmt.Errorf("transaction %d: write meta: %w", i, err)
		}

		if err := writeBody(zw, i, "req", txn.RequestBody, txn.RequestBodyExt); err != nil {
			return err
		}
		if err := writeBody(zw, i, "res", txn.ResponseBody, txn.ResponseBodyExt); err != nil {
			return err
		}
	}

	return zw.Close()
}

func writeBody(zw *zip.Writer, i int, label string, body []byte, ext string) error {
	if body == nil {
		return nil
	}
	if ext == "" {
		ext = "bin"
	}
	f, err := zw.Create(fmt.Sprintf("%d-%s.%s", i, label, ext))
	if err != nil {
		return fmt.Errorf("transaction %d: create %s body: %w", i, label, err)
	}
	if _, err := f.Write(body); err != nil {
		return fmt.Errorf("transaction %d: write %s body: %w", i, label, err)
	}
	return nil
}

// Bytes is a convenience method that builds the archive and returns the bytes.
func (b *Builder) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := b.Build(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
