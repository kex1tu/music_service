package resolver

import (
	"slices"
	"testing"
)

func TestUnifiedMatchRegressions(t *testing.T) {
	exact := EvaluateTrack("abcdef", "uvwxyz", 180, "abcdef", "uvwxyz - Topic", 180)
	for _, title := range []string{"abcdef (Uncensored)", "abcdef (Explicit)"} {
		e := EvaluateTrack("abcdef", "uvwxyz", 180, title, "uvwxyz - Topic", 180)
		if !e.Compatible || e.Score != exact.Score {
			t.Fatalf("version claim must not cause substring penalty: %+v", e)
		}
	}
	oliver := EvaluateTrack("abcdef", "Oliver", 180, "abcdef", "Oliver - Topic", 180)
	if !oliver.Compatible || oliver.Score != 100 {
		t.Fatalf("Oliver/live collision: %+v", oliver)
	}
	unrelated := calculateCandidateScore("zzzzzz", "qqqqqq", "abcdef", "uvwxyz", 180, 180, true, "ytmusic")
	if unrelated >= 25 {
		t.Fatalf("unrelated Topic passed: %d", unrelated)
	}
	for _, version := range []string{"Remix", "Live", "Slowed", "Instrumental"} {
		e := EvaluateTrack("abcdef", "uvwxyz", 180, "abcdef ("+version+")", "uvwxyz", 180)
		if e.Compatible || e.Score >= 70 {
			t.Fatalf("lost version %s: %+v", version, e)
		}
	}
	e := EvaluateTrack("abcdef", "", 180, "abcdef", "Other", 180)
	if e.Score >= 90 || e.ArtistSimilarity != 0 {
		t.Fatalf("missing artist bonus: %+v", e)
	}
	if ParseTrackIdentity("Song (Part II)").Title == ParseTrackIdentity("Song").Title {
		t.Fatal("lost meaningful parentheses")
	}
	if EvaluateTrack("Love", "ABBA", 180, "Glove", "ABBA", 180).TitleSimilarity >= 0.95 {
		t.Fatal("substring shortcut")
	}
}

func TestCandidateDeduplicationAndPolicies(t *testing.T) {
	items := []CandidateTrackItem{{URL: "https://www.youtube.com/watch?v=x", Title: "Song", Uploader: "Artist", Duration: 180}, {URL: "https://music.youtube.com/watch?v=x", Title: "Song", Uploader: "Artist", Duration: 180}, {URL: "https://soundcloud.com/a/b", Title: "Song (Clean)", Uploader: "Artist", Duration: 180}, {URL: "https://soundcloud.com/a/c", Title: "Another (Clean)", Uploader: "Other", Duration: 180}}
	got := RankCandidateItems(items, "Song", "Artist", 180, PolicyClean)
	if len(got) != 3 || got[0].URL != "https://soundcloud.com/a/b" || got[2].Evaluation.Compatible {
		t.Fatalf("policy/dedup: %+v", got)
	}
}

func TestAssignmentSkipsMissingURLAndWrongVersion(t *testing.T) {
	m := &FullReleaseMatcher{}
	for _, c := range []AlbumTrackCandidate{{Title: "Song", Artist: "Vega", Duration: 180}, {Title: "Song (Slowed)", Artist: "Vega", Duration: 180, VideoID: "x"}} {
		_, n := m.MatchTracklists([]ResolvedTrack{{Title: "Song", Artist: "Vega", Duration: 180}}, []AlbumTrackCandidate{c})
		if n != 0 {
			t.Fatalf("invalid candidate counted: %+v", c)
		}
	}
	_, n := m.MatchTracklists([]ResolvedTrack{{Title: "Song", Artist: "Vega", Duration: 180}, {Title: "Song", Artist: "Vega", Duration: 180}}, []AlbumTrackCandidate{{Title: "Song", Artist: "Vega", Duration: 180, VideoID: "x"}, {Title: "Song", Artist: "Vega", Duration: 180, VideoID: "x"}})
	if n != 1 {
		t.Fatalf("duplicate source counted twice: %d", n)
	}
	sc, _, _ := ScoreReleaseCandidate("soundcloud_set", true, 0)
	yt, st, _ := ScoreReleaseCandidate("ytmusic_album", true, 1)
	if sc >= yt || st != "unknown" {
		t.Fatalf("platform overrides identity %d/%d %s", sc, yt, st)
	}
}

func TestGlobalAssignmentAvoidsGreedyTrap(t *testing.T) {
	// First target can use either candidate; the second has just one compatible edge.
	targets := []ResolvedTrack{{Title: "Song One", Artist: "Vega", Duration: 180}, {Title: "Song One", Artist: "Vega", Duration: 190}}
	candidates := []AlbumTrackCandidate{{Title: "Song One", Artist: "Vega", Duration: 181, VideoID: "both"}, {Title: "Song One", Artist: "Vega", Duration: 170, VideoID: "first_only"}}
	mapping, n := assignTracklists(targets, candidates)
	if n != 2 || mapping[0] != "https://music.youtube.com/watch?v=first_only" {
		t.Fatalf("not a global assignment: %v %d", mapping, n)
	}
}

func TestUploaderIsNotAnArtistCredit(t *testing.T) {
	e := EvaluateTrack("Song", "Artist", 180, "Song", "Anonymous Uploads", 180, true)
	if !e.Compatible || len(e.Unknown) == 0 || e.Score > 74 {
		t.Fatalf("uploader treated as catalog artist: %+v", e)
	}
	e = EvaluateTrack("Song", "Artist", 180, "Song", "Different Artist", 180)
	if e.Compatible {
		t.Fatal("explicit catalog artist contradiction ignored")
	}
	e = EvaluateTrack("Song", "Artist", 180, "Different Artist - Song", "Anonymous Uploads", 180, true)
	if e.Compatible {
		t.Fatal("explicit title credit contradiction ignored")
	}
}

func TestDuplicateRepresentationDoesNotDependOnArrival(t *testing.T) {
	ytm := CandidateTrackItem{URL: "https://music.youtube.com/watch?v=same", Source: "ytmusic", Title: "Song (Live)", Uploader: "Artist", Duration: 180}
	yt := CandidateTrackItem{URL: "https://www.youtube.com/watch?v=same", Source: "youtube", Title: "Artist - Song", Uploader: "Artist - Topic", Duration: 180}
	for _, items := range [][]CandidateTrackItem{{ytm, yt}, {yt, ytm}} {
		got := RankCandidateItems(items, "Song", "Artist", 180, PolicyRelease)
		if len(got) != 1 || got[0].Source != "ytmusic" || got[0].Evaluation.Compatible {
			t.Fatalf("lost authoritative version annotation: %+v", got)
		}
	}
}

func TestVersionPreferenceCannotHideMissingIdentityEvidence(t *testing.T) {
	got := RankCandidateItems([]CandidateTrackItem{{URL: "https://soundcloud.com/a/unknown", Source: "soundcloud", Title: "Song (Uncensored)", Uploader: "Anonymous Uploads", Duration: 180}, {URL: "https://music.youtube.com/watch?v=known", Source: "ytmusic", Title: "Song (Clean)", Uploader: "Artist", Duration: 180}}, "Song", "Artist", 180, PolicyUncensored)
	if got[0].URL != "https://music.youtube.com/watch?v=known" {
		t.Fatalf("version claim compensated for unknown artist: %+v", got)
	}
}

func TestEvaluateTrackDurationBoundary(t *testing.T) {
	for _, tc := range []struct {
		name       string
		original   int
		candidate  int
		compatible bool
		known      bool
	}{
		{"short track below threshold", 150, 161, true, true},
		{"short track at threshold", 150, 162, true, true},
		{"short track above threshold", 150, 163, false, true},
		{"long track below threshold", 300, 323, true, true},
		{"long track at threshold", 300, 324, true, true},
		{"long track above threshold", 300, 325, false, true},
		{"unknown duration", 150, 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateTrack("Song", "Artist", tc.original, "Song", "Artist", tc.candidate)
			if got.DurationKnown != tc.known || got.Compatible != tc.compatible ||
				slices.Contains(got.Conflicts, "duration_mismatch") != !tc.compatible ||
				slices.Contains(got.Unknown, "duration") != !tc.known {
				t.Fatalf("duration %d vs %d: %+v", tc.original, tc.candidate, got)
			}
		})
	}
}

func TestEvaluateReleaseTrackUsesFixedDurationTolerance(t *testing.T) {
	for _, tc := range []struct {
		name      string
		target    int
		candidate int
		want      bool
	}{
		{"short track at 12 seconds", 150, 162, true},
		{"short track at 13 seconds", 150, 163, false},
		{"long track at 12 seconds", 300, 312, true},
		{"long track at 13 seconds", 300, 313, false},
		{"long track shorter by 12 seconds", 300, 288, true},
		{"long track shorter by 13 seconds", 300, 287, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateReleaseTrack("Song", "Artist", tc.target, "Song", "Artist", tc.candidate)
			if got.Compatible != tc.want || slices.Contains(got.Conflicts, "duration_mismatch") == tc.want {
				t.Fatalf("duration %d vs %d: %+v, want compatible=%v", tc.target, tc.candidate, got, tc.want)
			}
		})
	}
}

func TestAssignmentRequiresSameGuestCredits(t *testing.T) {
	for _, tc := range []struct {
		name, target, candidate string
		want                    int
	}{
		{"added guest", "Vega", "Vega & Guest", 0},
		{"partly matching guests", "Vega & Guest & Another", "Vega & Guest & Different", 0},
		{"equal credits in different order", "Vega & Guest & Another", "Vega feat. Another, Guest", 1},
		{"same solo artist", "Vega", "Vega - Topic", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, got := assignTracklists(
				[]ResolvedTrack{{Title: "Song", Artist: tc.target, Duration: 180}},
				[]AlbumTrackCandidate{{Title: "Song", Artist: tc.candidate, Duration: 180, VideoID: "x"}},
			)
			if got != tc.want {
				t.Fatalf("assigned %d source(s), want %d", got, tc.want)
			}
		})
	}
}

func TestAssignmentAcceptsOmittedGuestOnlyWithExactTrackEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, title, artist string
		duration            int
		want                int
	}{
		{"exact identity", "КАЧАЛКА", "Дмитрий Уткин", 126, 1},
		{"near duration", "КАЧАЛКА", "Дмитрий Уткин", 128, 1},
		{"loose duration", "КАЧАЛКА", "Дмитрий Уткин", 129, 0},
		{"different version", "КАЧАЛКА remix", "Дмитрий Уткин", 126, 0},
		{"explicitly different guest", "КАЧАЛКА", "Дмитрий Уткин\\Другой", 126, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, got := assignTracklists(
				[]ResolvedTrack{{Title: "КАЧАЛКА", Artist: "Дмитрий Уткин\\GAZIK 202", Duration: 126}},
				[]AlbumTrackCandidate{{Title: tc.title, Artist: tc.artist, Duration: tc.duration, VideoID: "x"}},
			)
			if got != tc.want {
				t.Fatalf("assigned %d source(s), want %d", got, tc.want)
			}
		})
	}
	if _, got := assignTracklists(
		[]ResolvedTrack{{Title: "Happy House", Artist: "Vega\\Guest", Duration: 126}},
		[]AlbumTrackCandidate{{Title: "House Happy", Artist: "Vega", Duration: 126, VideoID: "reordered"}},
	); got != 0 {
		t.Fatal("word overlap alone accepted an omitted guest credit")
	}
}

// Exercise the release assignment itself, not just its individual score.
func TestFullReleaseMatcher_DurationBoundary(t *testing.T) {
	m := &FullReleaseMatcher{}
	for _, tc := range []struct {
		name              string
		target, candidate int
		accepted          bool
	}{
		{"short track shorter by 12", 150, 138, true},
		{"short track longer by 12", 150, 162, true},
		{"short track shorter by 13", 150, 137, false},
		{"short track longer by 13", 150, 163, false},
		{"long track shorter by 12", 300, 288, true},
		{"long track longer by 12", 300, 312, true},
		{"long track shorter by 13", 300, 287, false},
		{"long track longer by 13", 300, 313, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			targets := []ResolvedTrack{
				{Title: "Song One", Artist: "Vega", Duration: tc.target},
				{Title: "Song Two", Artist: "Vega", Duration: 140},
			}
			candidates := []AlbumTrackCandidate{
				{Title: "Song One", Artist: "Vega", Duration: tc.candidate, VideoID: "boundary"},
				{Title: "Song Two", Artist: "Vega", Duration: 140, VideoID: "unaffected"},
			}
			mapping, count := m.MatchTracklists(targets, candidates)
			want := 1
			if tc.accepted {
				want++
			}
			if count != want || len(mapping) != want || mapping[1] != "https://music.youtube.com/watch?v=unaffected" {
				t.Fatalf("release assignment: count=%d mapping=%v, want %d with unaffected position 1", count, mapping, want)
			}
			if got, ok := mapping[0]; ok != tc.accepted || (ok && got != "https://music.youtube.com/watch?v=boundary") {
				t.Fatalf("boundary position: url=%q assigned=%v, want assigned=%v", got, ok, tc.accepted)
			}
		})
	}
}
