package mediafire

import "testing"

func TestDownloadLinkPattern(t *testing.T) {
	tests := []struct {
		name string
		page string
		want string
	}{
		{
			name: "download button",
			page: `<a aria-label="Download file" href="https://download1234.mediafire.com/abc/x/Song.zip" id="downloadButton">`,
			want: "https://download1234.mediafire.com/abc/x/Song.zip",
		},
		{name: "file page link", page: `<a href="https://www.mediafire.com/file/abc">`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(downloadLinkPattern.Find([]byte(tt.page))); got != tt.want {
				t.Errorf("link = %q, want %q", got, tt.want)
			}
		})
	}
}
