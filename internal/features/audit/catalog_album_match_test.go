package audit

import (
	"testing"

	"music-manager/internal/services/resolver"
)

func TestScoreCatalogAlbumRequiresTitleAndArtistEvidence(t *testing.T) {
	good := resolver.DeezerAlbum{ID: 11, Title: "Discovery", Artist: resolver.DeezerArtist{ID: 100, Name: "Daft Punk"}, NbTracks: 14}
	wrongArtist := resolver.DeezerAlbum{ID: 12, Title: "Discovery", Artist: resolver.DeezerArtist{ID: 101, Name: "Another Artist"}, NbTracks: 14}
	wrongTitle := resolver.DeezerAlbum{ID: 13, Title: "Homework", Artist: resolver.DeezerArtist{ID: 100, Name: "Daft Punk"}, NbTracks: 16}
	if _, ok := scoreCatalogAlbum("Discovery", "Daft Punk", 14, wrongArtist); ok {
		t.Fatal("same-title release by a different artist must not be accepted")
	}
	if _, ok := scoreCatalogAlbum("Discovery", "Daft Punk", 14, wrongTitle); ok {
		t.Fatal("same-artist release with a different title must not be accepted")
	}
	if score, ok := scoreCatalogAlbum("Discovery", "Daft Punk", 14, good); !ok || score < 99 {
		t.Fatalf("exact album should be a high-confidence candidate, score=%v accepted=%v", score, ok)
	}
}
