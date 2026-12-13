package resolver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"music-manager/internal/core/mediaexec"
	"music-manager/internal/id3"
)

// yt-dlp versions can expose credits as either legacy strings or lists.
type bandcampEntry struct {
	ytDlpEntry
	Artists      []string `json:"artists"`
	AlbumArtists []string `json:"album_artists"`
}

func bandcampPage(rawURL, kind string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return (host == "bandcamp.com" || strings.HasSuffix(host, ".bandcamp.com")) &&
		strings.HasPrefix(u.Path, "/"+kind+"/") && strings.Trim(u.Path[len(kind)+2:], "/") != ""
}

func bandcampCredit(names []string, fallback string) []string {
	if id3.FormatMultiValue(names) == "" {
		names = id3.ParseMultiValue(fallback)
	}
	var artists []string
	for _, name := range names {
		primary, featured := ExtractFeatFromText(name)
		artists = append(artists, primary)
		artists = append(artists, featured...)
	}
	return id3.ParseMultiValue(id3.FormatMultiValue(artists))
}

func bandcampAlbumCredit(e bandcampEntry) string {
	return id3.FormatMultiValue(bandcampCredit(e.AlbumArtists, e.AlbumArtist))
}

func bandcampTrackMetadata(e bandcampEntry) (string, string) {
	artists := bandcampCredit(e.Artists, e.Artist)
	if len(artists) == 0 {
		artists = bandcampCredit(e.AlbumArtists, e.AlbumArtist)
	}
	if len(artists) == 0 {
		artists = bandcampCredit(nil, e.Uploader)
	}
	title := strings.TrimSpace(e.Track)
	if title == "" {
		title = strings.TrimSpace(e.Title)
		// yt-dlp's display title can include the artist; do not split
		// arbitrary hyphens in the actual song title.
		for _, credit := range []string{e.Artist, e.Uploader, id3.FormatMultiValue(artists)} {
			credit = strings.TrimSpace(credit)
			if credit != "" {
				title = strings.TrimPrefix(title, credit+" - ")
			}
		}
	}
	clean, featured := ExtractFeatFromText(title)
	if strings.TrimSpace(clean) != "" {
		title = clean
		artists = append(artists, featured...)
	}
	return title, id3.FormatMultiValue(artists)
}

func bandcampPosition(e bandcampEntry, fallback int) int {
	for _, value := range []any{e.TrackNumber, e.PlaylistIndex} {
		switch n := value.(type) {
		case float64:
			if n > 0 {
				return int(n)
			}
		case string:
			if pos, err := strconv.Atoi(n); err == nil && pos > 0 {
				return pos
			}
		}
	}
	return fallback
}

func bandcampTrackURL(e bandcampEntry, input string) string {
	for _, candidate := range []string{e.WebpageURL, e.URL, input} {
		if bandcampPage(candidate, "track") {
			return candidate
		}
	}
	return ""
}

// Fetch full metadata, never flat playlist entries. No audio is downloaded.
func fetchBandcampEntries(ctx context.Context, rawURL string, single bool) ([]bandcampEntry, error) {
	args := []string{"--ignore-config", "--no-download-archive", "--skip-download", "--dump-json", "--no-flat-playlist", "--no-warnings"}
	if single {
		args = append(args, "--no-playlist")
	}
	args = append(args, "--", rawURL)
	cmd := mediaexec.CommandContext(ctx, "yt-dlp", args...)
	defer cmd.Close()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("Bandcamp extraction failed: %w: %s", err, CleanYtDlpStderr(stderr.String()))
	}

	var entries []bandcampEntry
	scanner := bufio.NewScanner(&stdout)
	scanner.Buffer(make([]byte, 1024*1024), 10*1024*1024)
	for scanner.Scan() {
		var e bandcampEntry
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("Bandcamp metadata: %w", err)
		}
		if e.ID != "" || e.WebpageURL != "" || e.URL != "" {
			entries = append(entries, e)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

func (r *SourceResolver) resolveBandcamp(ctx context.Context, rawURL string) (*ReleaseMetadata, []ResolvedTrack, error) {
	return resolveBandcampMetadata(ctx, rawURL, fetchBandcampEntries)
}

func resolveBandcampMetadata(ctx context.Context, rawURL string, fetch func(context.Context, string, bool) ([]bandcampEntry, error)) (*ReleaseMetadata, []ResolvedTrack, error) {
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	single := bandcampPage(rawURL, "track")
	if !single && !bandcampPage(rawURL, "album") {
		return nil, nil, fmt.Errorf("Bandcamp: expected a track or album URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	entries, err := fetch(ctx, rawURL, single)
	if err != nil {
		return nil, nil, err
	}
	if len(entries) == 0 {
		return nil, nil, fmt.Errorf("Bandcamp: no tracks found")
	}

	first := entries[0]
	firstTitle, firstArtist := bandcampTrackMetadata(first)
	albumTitle := strings.TrimSpace(first.Album)
	if albumTitle == "" && !single {
		albumTitle = strings.TrimSpace(first.PlaylistTitle)
	}
	if albumTitle == "" {
		albumTitle = firstTitle
	}
	albumArtist := ""
	for _, e := range entries {
		if albumArtist = bandcampAlbumCredit(e); albumArtist != "" {
			break
		}
	}
	if albumArtist == "" {
		albumArtist = firstArtist
	}
	total := len(entries)
	meta := &ReleaseMetadata{
		AlbumTitle:  albumTitle,
		AlbumArtist: albumArtist,
		CoverURL:    first.Thumbnail,
		Year:        first.ReleaseYear,
		Genre:       first.Genre,
		TotalTracks: total,
	}
	tracks := make([]ResolvedTrack, 0, total)
	for i, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		input := ""
		if single {
			input = rawURL
		}
		trackURL := bandcampTrackURL(e, input)
		if trackURL == "" {
			return nil, nil, fmt.Errorf("Bandcamp: missing track URL at position %d", i+1)
		}
		duration := int(e.Duration)
		if duration <= 0 {
			retryCtx, retryCancel := context.WithTimeout(ctx, 12*time.Second)
			details, retryErr := fetch(retryCtx, trackURL, true)
			retryCancel()
			if retryErr == nil && len(details) == 1 && (e.ID == "" || details[0].ID == e.ID) && details[0].Duration > 0 {
				duration = int(details[0].Duration)
			}
			// A failed retry must not erase the track or invent a duration.
			if duration < 0 {
				duration = 0
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}

		title, artist := bandcampTrackMetadata(e)
		trackAlbum := strings.TrimSpace(e.Album)
		if trackAlbum == "" {
			trackAlbum = albumTitle
		}
		trackAlbumArtist := bandcampAlbumCredit(e)
		if trackAlbumArtist == "" {
			trackAlbumArtist = albumArtist
		}
		trackID := e.ID
		if trackID == "" {
			trackID = strconv.Itoa(i + 1)
		}
		tr := ResolvedTrack{
			TrackID:        "yt_" + trackID,
			TrackNumber:    bandcampPosition(e, i+1),
			TrackTotal:     &total,
			DiscNumber:     1,
			Title:          title,
			Artist:         artist,
			Album:          trackAlbum,
			AlbumArtist:    trackAlbumArtist,
			Duration:       duration,
			AudioSourceURL: trackURL,
			Status:         "pending",
		}
		if e.Thumbnail != "" {
			cover := e.Thumbnail
			tr.CoverURL = &cover
		}
		if e.ReleaseYear > 0 {
			year := e.ReleaseYear
			tr.Year = &year
		}
		if e.Genre != "" {
			genre := e.Genre
			tr.Genre = &genre
		}
		tracks = append(tracks, tr)
	}
	return meta, tracks, nil
}
