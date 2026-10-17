package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestChannelOrderStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", channelOrderFile)

	s := loadChannelOrderStore(path)
	if got := s.Load("T1"); got != nil {
		t.Fatalf("empty store Load = %v, want nil", got)
	}
	s.Save("T1", map[string][]string{"Channels": {"C2", "C1"}})
	s.Save("T2", map[string][]string{"Direct Messages": {"D1"}})

	// Restart: a fresh store reads the file back.
	r := loadChannelOrderStore(path)
	if got, want := r.Load("T1"), map[string][]string{"Channels": {"C2", "C1"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("T1 after reload = %v, want %v", got, want)
	}
	if got, want := r.Load("T2"), map[string][]string{"Direct Messages": {"D1"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("T2 after reload = %v, want %v", got, want)
	}

	// Reset (empty map) removes only that workspace.
	r.Save("T1", nil)
	r2 := loadChannelOrderStore(path)
	if got := r2.Load("T1"); got != nil {
		t.Fatalf("T1 after reset = %v, want nil", got)
	}
	if r2.Load("T2") == nil {
		t.Fatal("reset of T1 dropped T2")
	}
}

func TestChannelOrderStoreLoadReturnsCopy(t *testing.T) {
	s := loadChannelOrderStore(filepath.Join(t.TempDir(), channelOrderFile))
	s.Save("T1", map[string][]string{"Channels": {"C1", "C2"}})
	got := s.Load("T1")
	got["Channels"][0] = "mutated"
	if s.Load("T1")["Channels"][0] != "C1" {
		t.Fatal("Load leaked internal state")
	}
}

func TestChannelOrderStoreCorruptFileIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), channelOrderFile)
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := loadChannelOrderStore(path)
	if got := s.Load("T1"); got != nil {
		t.Fatalf("corrupt file Load = %v, want nil", got)
	}
	s.Save("T1", map[string][]string{"Channels": {"C1"}})
	if loadChannelOrderStore(path).Load("T1") == nil {
		t.Fatal("Save after corrupt load did not rewrite the file")
	}
}
