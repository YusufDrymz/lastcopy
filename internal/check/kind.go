package check

import (
	"path"
	"strings"
)

type Kind string

const (
	Photo    Kind = "photo"
	Video    Kind = "video"
	Audio    Kind = "audio"
	Document Kind = "document"
	Archive  Kind = "archive"
	Other    Kind = "other"
)

var kinds = map[string]Kind{}

func init() {
	for kind, exts := range map[Kind]string{
		Photo:    "jpg jpeg jpe png gif webp bmp tif tiff heic heif avif raw cr2 cr3 nef arw dng orf rw2 raf pef srw psd",
		Video:    "mp4 mov avi mkv wmv flv m4v mpg mpeg 3gp mts m2ts webm vob",
		Audio:    "mp3 m4a wav flac aac ogg opus wma aiff aif amr",
		Document: "pdf doc docx xls xlsx ppt pptx odt ods odp rtf txt md csv pages numbers key epub mobi html htm eml pst mbox vcf ics udf",
		Archive:  "zip rar 7z tar gz tgz bz2 xz iso dmg img vhd vhdx vmdk bak",
	} {
		for ext := range strings.FieldsSeq(exts) {
			kinds["."+ext] = kind
		}
	}
}

func KindOf(name string) Kind {
	if k, ok := kinds[strings.ToLower(path.Ext(name))]; ok {
		return k
	}
	return Other
}
