package db

import (
	"path/filepath"
	"testing"
)

func TestRadarReleaseReusesMusicBrainzCardWhenDeezerIsAdded(t *testing.T) {
	database, err := Open(filepath.Join(t.TempDir(), "radar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	group := RadarReleaseEntity{ArtistName: "Artist", Title: "Record", MusicBrainzID: "group", Status: "downloaded"}
	if err := database.UpsertRadarRelease(t.Context(), &group); err != nil {
		t.Fatal(err)
	}
	edition := RadarReleaseEntity{ArtistName: "ARTIST", Title: "RECORD", DeezerID: "55", MusicBrainzID: "group", IsRadar: true}
	if err := database.UpsertRadarRelease(t.Context(), &edition); err != nil {
		t.Fatal(err)
	}
	if edition.ID != group.ID || edition.Status != "downloaded" || edition.IsRadar {
		t.Fatalf("promotion changed the card: before %+v, after %+v", group, edition)
	}
}

func TestRadarReplacesSourceCreditsAndPreservesEdition(t *testing.T) {
	database, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := t.Context()
	mustReleaseSQL(t, database.Conn(), `INSERT INTO artists(id, name, clean_name, deezer_id) VALUES
		(71,'Twin','twin','101'), (72,'Twin','twin','102'), (73,'Guest','guest',NULL)`)
	upsert := func(r RadarReleaseEntity) RadarReleaseEntity {
		t.Helper()
		if err := database.UpsertRadarRelease(ctx, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	check := func(artistID int64, count int) {
		t.Helper()
		releases, err := QueryArtistDiscography(ctx, database.Conn(), "", artistID)
		if len(releases) != count || err != nil {
			t.Fatalf("artist %d: got %d releases, want %d, err=%v", artistID, len(releases), count, err)
		}
	}
	edition := upsert(RadarReleaseEntity{Title: "Deluxe", ArtistName: "Twin, Guest", DeezerID: "42",
		MusicBrainzID: "group", Year: 2022, ReleaseDate: "2022-04-01", TrackCount: 15,
		ProviderCredits: []RadarCredit{{Name: "Twin", ExternalID: "101"}, {Name: "Guest"}}})
	check(71, 1)
	check(72, 0)
	check(73, 1)
	group := upsert(RadarReleaseEntity{Title: "Original", ArtistName: "Guest", MusicBrainzID: "group",
		Year: 1990, ReleaseDate: "1990-01-01", TrackCount: 9, ProviderCredits: []RadarCredit{{Name: "Guest"}}})
	if group.ID != edition.ID {
		t.Fatalf("group ID %d, edition ID %d", group.ID, edition.ID)
	}
	edition.ProviderCredits = edition.ProviderCredits[:1]
	edition.ArtistName = "Twin"
	upsert(edition)
	check(73, 1)
	group.ProviderCredits = []RadarCredit{}
	upsert(group)
	check(73, 0)
	check(71, 1)
	check(72, 0)
	card, err := database.GetRadarReleaseByID(ctx, edition.ID)
	if err != nil || card.Title != "Deluxe" || card.Year != 2022 || card.ReleaseDate != "2022-04-01" || card.TrackCount != 15 {
		t.Fatalf("edition metadata changed: %+v, err=%v", card, err)
	}
}

func TestRadarMergePreservesBothDownloadReceipts(t *testing.T) {
	for _, both := range []bool{false, true} {
		name := "only-placeholder"
		if both {
			name = "both"
		}
		t.Run(name, func(t *testing.T) {
			database, err := Open(filepath.Join(t.TempDir(), "radar.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer database.Close()
			ctx := t.Context()
			edition := RadarReleaseEntity{ArtistName: "Artist", Title: "Edition", DeezerID: "55", SourceURL: "https://www.deezer.com/album/55", Status: "new"}
			group := RadarReleaseEntity{ArtistName: "Artist", Title: "Group", MusicBrainzID: "group", SourceURL: "https://musicbrainz.org/release-group/group", Status: "downloaded"}
			for _, row := range []*RadarReleaseEntity{&edition, &group} {
				if err := database.UpsertRadarRelease(ctx, row); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := database.Conn().ExecContext(ctx, "INSERT INTO radar_download_receipts(release_id, job_id, previous_job_id) VALUES(?, 'old-job', 'older-job')", group.ID); err != nil {
				t.Fatal(err)
			}
			if both {
				if _, err := database.Conn().ExecContext(ctx, "INSERT INTO radar_download_receipts(release_id, job_id) VALUES(?, 'concrete-job')", edition.ID); err != nil {
					t.Fatal(err)
				}
			}
			edition.MusicBrainzID = "group"
			if err := database.UpsertRadarRelease(ctx, &edition); err != nil {
				t.Fatal(err)
			}
			var current, previous string
			if err := database.Conn().QueryRowContext(ctx, "SELECT job_id, previous_job_id FROM radar_download_receipts WHERE release_id=?", edition.ID).Scan(&current, &previous); err != nil {
				t.Fatal(err)
			}
			if (!both && (current != "old-job" || previous != "older-job")) || (both && current != "concrete-job") {
				t.Fatalf("incorrect surviving receipt: %q %q", current, previous)
			}
			var count int
			if err := database.Conn().QueryRowContext(ctx, "SELECT count(*) FROM radar_download_receipt_history WHERE release_id=? AND job_id='old-job'", edition.ID).Scan(&count); err != nil || count != 1 {
				t.Fatalf("placeholder receipt lost: %d %v", count, err)
			}
			if err := database.Conn().QueryRowContext(ctx, "SELECT count(*) FROM radar_releases WHERE id=?", group.ID).Scan(&count); err != nil || count != 0 {
				t.Fatalf("fixture did not merge: %d %v", count, err)
			}
		})
	}
}
