package report

// A text with a bar has one form for a single file and one for more.
var texts = map[string]map[string]string{
	"en": {
		"verdict.safe":        "Safe to erase",
		"verdict.safe.folder": "Safe to delete this folder",
		"verdict.likely":      "Probably safe, not confirmed",
		"verdict.not_safe":    "Do not erase yet",
		"verdict.incomplete":  "Could not check everything",
		"verdict.nothing":     "No files found",

		"reason.only_here":    "{n} file ({size}) exists nowhere else.|{n} files ({size}) exist nowhere else.",
		"reason.unverified":   "{n} file ({size}) could not be read.|{n} files ({size}) could not be read.",
		"reason.not_examined": "{n} item on the drive could not be examined.|{n} items on the drive could not be examined.",
		"reason.quick":        "{n} file ({size}) was only compared by size and first bytes.|{n} files ({size}) were only compared by size and first bytes.",
		"reason.offline":      "{n} file ({size}) has its only known copy on {name}, which was not attached.|{n} files ({size}) have their only known copy on {name}, which was not attached.",
		"reason.unsure_disk":  "{n} file ({size}) is on {name}, which may share hardware with this drive.|{n} files ({size}) are on {name}, which may share hardware with this drive.",
		"reason.same_disk":    "{n} file ({size}) has its copy on the same physical disk ({name}). Fine for deleting this folder, not for erasing the disk.|{n} files ({size}) have their copy on the same physical disk ({name}). Fine for deleting this folder, not for erasing the disk.",
		"reason.trash":        "{n} file in the trash of the drive was not checked.|{n} files in the trash of the drive were not checked.",
		"reason.links":        "{n} symbolic link was skipped.|{n} symbolic links were skipped.",
		"reason.empty":        "{n} empty file was left out.|{n} empty files were left out.",
		"reason.forks":        "{n} file also has a Mac resource fork, which was not compared.|{n} files also have a Mac resource fork, which was not compared.",
		"reason.reused":       "{n} file was not read again because it was read in the last 24 hours and has not changed.|{n} files were not read again because they were read in the last 24 hours and have not changed.",

		"checked": "Checked", "files": "files", "places": "Compared with", "missing": "Files that exist only here or could not be read",
		"file": "File", "size": "Size", "modified": "Modified", "note": "Note", "more": "more, see the CSV export",
		"smaller": "looks like", "seen": "files", "remembered": "remembered on",
		"foot": "Copies were confirmed by comparing SHA-256 hashes of complete files at the time above. Later changes are not covered.",
	},
	"tr": {
		"verdict.safe":        "Silmek güvenli",
		"verdict.safe.folder": "Bu klasörü silmek güvenli",
		"verdict.likely":      "Muhtemelen güvenli, doğrulanmadı",
		"verdict.not_safe":    "Henüz silme",
		"verdict.incomplete":  "Her şey kontrol edilemedi",
		"verdict.nothing":     "Dosya bulunamadı",

		"reason.only_here":    "{n} dosya ({size}) başka hiçbir yerde yok.",
		"reason.unverified":   "{n} dosya ({size}) okunamadı.",
		"reason.not_examined": "Diskteki {n} öğe incelenemedi.",
		"reason.quick":        "{n} dosya ({size}) sadece boyut ve ilk baytlarla karşılaştırıldı.",
		"reason.offline":      "{n} dosyanın ({size}) bilinen tek kopyası, takılı olmayan {name} diskinde.",
		"reason.unsure_disk":  "{n} dosya ({size}) {name} üzerinde, ama orası bu diskle aynı donanımda olabilir.",
		"reason.same_disk":    "{n} dosyanın ({size}) kopyası aynı fiziksel diskte ({name}). Bu klasörü silmek için sorun değil, diski silmek için yetmez.",
		"reason.trash":        "Diskin çöp kutusundaki {n} dosya kontrol edilmedi.",
		"reason.links":        "{n} sembolik bağlantı atlandı.",
		"reason.empty":        "{n} boş dosya hesaba katılmadı.",
		"reason.forks":        "{n} dosyanın ayrıca Mac resource fork'u var, bu kısım karşılaştırılmadı.",
		"reason.reused":       "{n} dosya yeniden okunmadı, çünkü son 24 saatte okundu ve değişmedi.",

		"checked": "Kontrol edilen", "files": "dosya", "places": "Karşılaştırılan yerler", "missing": "Sadece burada olan veya okunamayan dosyalar",
		"file": "Dosya", "size": "Boyut", "modified": "Değiştirilme", "note": "Not", "more": "dosya daha, tamamı CSV dosyasında",
		"smaller": "şuna benziyor:", "seen": "dosya", "remembered": "hatırlanma tarihi",
		"foot": "Kopyalar, yukarıdaki tarihte dosyaların tamamının SHA-256 özeti karşılaştırılarak doğrulandı. Sonraki değişiklikleri kapsamaz.",
	},
}
