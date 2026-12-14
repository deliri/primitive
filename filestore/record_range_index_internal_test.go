package filestore

import (
	"bytes"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/lineio"
)

func TestRecordRangeIndexRequiresExactlyOneTuple(t *testing.T) {
	t.Parallel()
	want, err := lineio.NewRecordRange(7, 13, lineio.RecordFramingLF)
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := WriteRecordRangeIndex(&data, want); err != nil {
		t.Fatal(err)
	}
	if data.Len() != RecordRangeIndexBytes {
		t.Fatalf("encoded size = %d, want %d", data.Len(), RecordRangeIndexBytes)
	}
	data.WriteByte(0)
	for size := 0; size <= data.Len(); size++ {
		got, err := decodeRecordRangeIndex(data.Bytes()[:size])
		if size == RecordRangeIndexBytes {
			if err != nil || got != want {
				t.Fatalf("complete tuple = (%v, %v), want (%v, nil)", got, err, want)
			}
		} else if !errors.Is(err, core.ErrFilestoreContract) || got != (lineio.RecordRange{}) {
			t.Fatalf("size %d decoded to (%v, %v), want zero range and contract error", size, got, err)
		}
	}
}
