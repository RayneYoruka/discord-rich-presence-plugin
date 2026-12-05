package main

import (
	"errors"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
	"github.com/stretchr/testify/mock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("headCoverArt", func() {
	BeforeEach(func() {
		pdk.ResetMock()
		host.HTTPMock.ExpectedCalls = nil
		host.HTTPMock.Calls = nil
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
	})

	It("returns Location header and definitive=true on 307 response", func() {
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.Method == "HEAD" &&
				req.URL == "https://coverartarchive.org/release/test-mbid/front-500" &&
				req.NoFollowRedirects
		})).Return(&host.HTTPResponse{
			StatusCode: 307,
			Headers:    map[string]string{"Location": "https://archive.org/download/mbid-test/thumb500.jpg"},
		}, nil)

		result, definitive := headCoverArt("https://coverartarchive.org/release/test-mbid/front-500")
		Expect(result).To(Equal("https://archive.org/download/mbid-test/thumb500.jpg"))
		Expect(definitive).To(BeTrue())
	})

	It("returns a definitive miss on 404", func() {
		host.HTTPMock.On("Send", mock.Anything).Return(&host.HTTPResponse{StatusCode: 404}, nil)
		result, definitive := headCoverArt("https://coverartarchive.org/release/no-art/front-500")
		Expect(result).To(BeEmpty())
		Expect(definitive).To(BeTrue())
	})

	It("does not treat network errors as definitive", func() {
		host.HTTPMock.On("Send", mock.Anything).Return((*host.HTTPResponse)(nil), errors.New("connection refused"))
		result, definitive := headCoverArt("https://coverartarchive.org/release/err/front-500")
		Expect(result).To(BeEmpty())
		Expect(definitive).To(BeFalse())
	})
})

var _ = Describe("rewriteArtworkURL", func() {
	It("replaces a private origin and preserves the signed query", func() {
		result, err := rewriteArtworkURL(
			"http://192.168.0.100:4533/rest/getCoverArt?id=track1&token=abc",
			"https://navi.example.org",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("https://navi.example.org/rest/getCoverArt?id=track1&token=abc"))
	})

	It("preserves a public server path prefix", func() {
		result, err := rewriteArtworkURL(
			"http://localhost:4533/rest/getCoverArt?id=track1",
			"https://example.org/music/",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("https://example.org/music/rest/getCoverArt?id=track1"))
	})

	It("does not duplicate a path prefix already present in the generated URL", func() {
		result, err := rewriteArtworkURL(
			"http://localhost:4533/music/share/img/token?size=300",
			"https://example.org/music",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("https://example.org/music/share/img/token?size=300"))
	})

	It("accepts an absolute path returned by the artwork service", func() {
		result, err := rewriteArtworkURL("/rest/getCoverArt?id=track1", "https://example.org")
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("https://example.org/rest/getCoverArt?id=track1"))
	})

	It("rejects non-HTTP schemes and credentials in the public URL", func() {
		_, err := rewriteArtworkURL("http://localhost/art", "ftp://example.org")
		Expect(err).To(HaveOccurred())
		_, err = rewriteArtworkURL("http://localhost/art", "https://user:pass@example.org")
		Expect(err).To(HaveOccurred())
	})
})

var _ = Describe("getImageURL", func() {
	BeforeEach(func() {
		pdk.ResetMock()
		host.CacheMock.ExpectedCalls = nil
		host.CacheMock.Calls = nil
		host.ArtworkMock.ExpectedCalls = nil
		host.ArtworkMock.Calls = nil
		host.HTTPMock.ExpectedCalls = nil
		host.HTTPMock.Calls = nil
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
	})

	It("returns Navidrome's generated artwork URL when no public URL is configured", func() {
		pdk.PDKMock.On("GetConfig", publicServerURLKey).Return("", false)
		host.ArtworkMock.On("GetTrackUrl", "track1", int32(300)).Return("https://music.example.org/rest/getCoverArt?id=track1", nil)

		Expect(getImageURL("testuser", scrobbler.TrackInfo{ID: "track1"})).
			To(Equal("https://music.example.org/rest/getCoverArt?id=track1"))
	})

	It("uses the configured public URL for a locally connected client", func() {
		pdk.PDKMock.On("GetConfig", publicServerURLKey).Return("https://navi.example.org", true)
		host.ArtworkMock.On("GetTrackUrl", "track1", int32(300)).
			Return("http://192.168.0.100:4533/rest/getCoverArt?id=track1&token=abc", nil)

		Expect(getImageURL("testuser", scrobbler.TrackInfo{ID: "track1"})).
			To(Equal("https://navi.example.org/rest/getCoverArt?id=track1&token=abc"))
	})

	It("returns empty when the generated artwork URL cannot be obtained", func() {
		pdk.PDKMock.On("GetConfig", publicServerURLKey).Return("", false)
		host.ArtworkMock.On("GetTrackUrl", "track1", int32(300)).Return("", errors.New("not found"))
		Expect(getImageURL("testuser", scrobbler.TrackInfo{ID: "track1"})).To(BeEmpty())
	})

	It("returns empty for localhost when no public URL is configured", func() {
		pdk.PDKMock.On("GetConfig", publicServerURLKey).Return("", false)
		host.ArtworkMock.On("GetTrackUrl", "track1", int32(300)).Return("http://localhost:4533/art.jpg", nil)
		Expect(getImageURL("testuser", scrobbler.TrackInfo{ID: "track1"})).To(BeEmpty())
	})

	It("keeps CAA higher priority than the public server URL", func() {
		pdk.PDKMock.ExpectedCalls = nil
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("true", true)
		host.CacheMock.On("GetString", "caa.artwork.album-id").Return("https://archive.org/art.jpg", true, nil)

		Expect(getImageURL("testuser", scrobbler.TrackInfo{ID: "track1", MBZAlbumID: "album-id"})).
			To(Equal("https://archive.org/art.jpg"))
		host.ArtworkMock.AssertNotCalled(GinkgoT(), "GetTrackUrl", mock.Anything, mock.Anything)
	})
})

var _ = Describe("getImageViaCoverArt", func() {
	BeforeEach(func() {
		pdk.ResetMock()
		host.CacheMock.ExpectedCalls = nil
		host.CacheMock.Calls = nil
		host.HTTPMock.ExpectedCalls = nil
		host.HTTPMock.Calls = nil
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
	})

	It("returns cached URL on cache hit", func() {
		host.CacheMock.On("GetString", "caa.artwork.album-123").Return("https://archive.org/cached.jpg", true, nil)

		result := getImageViaCoverArt("album-123", "rg-456")
		Expect(result).To(Equal("https://archive.org/cached.jpg"))
		host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
	})

	It("returns empty on cache hit with empty string (known miss)", func() {
		host.CacheMock.On("GetString", "caa.artwork.album-123").Return("", true, nil)

		result := getImageViaCoverArt("album-123", "rg-456")
		Expect(result).To(BeEmpty())
		host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
	})

	It("returns release URL on 307 and caches it", func() {
		host.CacheMock.On("GetString", "caa.artwork.album-123").Return("", false, nil)
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.URL == "https://coverartarchive.org/release/album-123/front-500"
		})).Return(&host.HTTPResponse{
			StatusCode: 307,
			Headers:    map[string]string{"Location": "https://archive.org/release-art.jpg"},
		}, nil)
		host.CacheMock.On("SetString", "caa.artwork.album-123", "https://archive.org/release-art.jpg", int64(86400)).Return(nil)

		result := getImageViaCoverArt("album-123", "rg-456")
		Expect(result).To(Equal("https://archive.org/release-art.jpg"))
		host.CacheMock.AssertCalled(GinkgoT(), "SetString", "caa.artwork.album-123", "https://archive.org/release-art.jpg", int64(86400))
	})

	It("falls back to release-group when release returns 404", func() {
		host.CacheMock.On("GetString", "caa.artwork.album-123").Return("", false, nil)
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.URL == "https://coverartarchive.org/release/album-123/front-500"
		})).Return(&host.HTTPResponse{StatusCode: 404}, nil)
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.URL == "https://coverartarchive.org/release-group/rg-456/front-500"
		})).Return(&host.HTTPResponse{
			StatusCode: 307,
			Headers:    map[string]string{"Location": "https://archive.org/rg-art.jpg"},
		}, nil)
		host.CacheMock.On("SetString", "caa.artwork.album-123", "https://archive.org/rg-art.jpg", int64(86400)).Return(nil)

		result := getImageViaCoverArt("album-123", "rg-456")
		Expect(result).To(Equal("https://archive.org/rg-art.jpg"))
	})

	It("caches empty string when both release and release-group fail", func() {
		host.CacheMock.On("GetString", "caa.artwork.album-123").Return("", false, nil)
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.URL == "https://coverartarchive.org/release/album-123/front-500"
		})).Return(&host.HTTPResponse{StatusCode: 404}, nil)
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.URL == "https://coverartarchive.org/release-group/rg-456/front-500"
		})).Return(&host.HTTPResponse{StatusCode: 404}, nil)
		host.CacheMock.On("SetString", "caa.artwork.album-123", "", int64(14400)).Return(nil)

		result := getImageViaCoverArt("album-123", "rg-456")
		Expect(result).To(BeEmpty())
		host.CacheMock.AssertCalled(GinkgoT(), "SetString", "caa.artwork.album-123", "", int64(14400))
	})

	It("does not cache miss on transient failure", func() {
		host.CacheMock.On("GetString", "caa.artwork.album-123").Return("", false, nil)
		// Both requests fail with network errors (transient)
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.URL == "https://coverartarchive.org/release/album-123/front-500"
		})).Return((*host.HTTPResponse)(nil), errors.New("connection refused"))
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.URL == "https://coverartarchive.org/release-group/rg-456/front-500"
		})).Return((*host.HTTPResponse)(nil), errors.New("timeout"))

		result := getImageViaCoverArt("album-123", "rg-456")
		Expect(result).To(BeEmpty())
		// Should NOT cache the miss since failures were transient
		host.CacheMock.AssertNotCalled(GinkgoT(), "SetString", mock.Anything, mock.Anything, mock.Anything)
	})

	It("tries only release-group when MBZAlbumID is empty", func() {
		host.CacheMock.On("GetString", "caa.artwork.rg.rg-456").Return("", false, nil)
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.URL == "https://coverartarchive.org/release-group/rg-456/front-500"
		})).Return(&host.HTTPResponse{
			StatusCode: 307,
			Headers:    map[string]string{"Location": "https://archive.org/rg-art.jpg"},
		}, nil)
		host.CacheMock.On("SetString", "caa.artwork.rg.rg-456", "https://archive.org/rg-art.jpg", int64(86400)).Return(nil)

		result := getImageViaCoverArt("", "rg-456")
		Expect(result).To(Equal("https://archive.org/rg-art.jpg"))
	})

	It("returns empty when both IDs are empty", func() {
		result := getImageViaCoverArt("", "")
		Expect(result).To(BeEmpty())
		host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
		host.CacheMock.AssertNotCalled(GinkgoT(), "GetString", mock.Anything)
	})
})
