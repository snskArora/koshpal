package store

import (
	"context"
	"os"
	"testing"
)

func TestMigrateAndEnsureUser(t *testing.T) {
	url := os.Getenv("KOSHPAL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KOSHPAL_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for range 2 {
		if err := s.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	a, err := s.EnsureUser(ctx, "Tester", true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.EnsureUser(ctx, "tester", false)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID || b.Name != "Tester" || !b.SiteAdmin {
		t.Fatalf("second call returned a different user: %+v vs %+v", a, b)
	}
	if _, err := s.EnsureUser(ctx, "bad name!", false); err == nil {
		t.Fatal("invalid name was accepted")
	}
}
