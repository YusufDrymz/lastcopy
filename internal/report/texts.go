package report

var texts = map[string]map[string]string{
	"en": {
		"verdict.safe":       "Safe to erase",
		"verdict.likely":     "Probably safe, not confirmed",
		"verdict.not_safe":   "Do not erase yet",
		"verdict.incomplete": "Could not check everything",
		"verdict.nothing":    "No files found",

		"reason.only_here":    "{n} files ({size}) exist nowhere else.",
		"reason.unverified":   "{n} files ({size}) could not be read.",
		"reason.not_examined": "{n} items on the drive could not be examined.",
		"reason.quick":        "{n} files ({size}) were only compared by size and first bytes.",
		"reason.offline":      "{n} files ({size}) have their only known copy on {name}, which was not attached.",
		"reason.unsure_disk":  "{n} files ({size}) are on {name}, which may share hardware with this drive.",
		"reason.same_disk":    "{n} files ({size}) have their copy on the same physical disk ({name}). Fine for deleting this folder, not for erasing the disk.",
		"reason.trash":        "The trash on the drive was not checked.",
		"reason.links":        "{n} symbolic links were skipped.",

		"checked": "Checked", "files": "files", "places": "Compared with", "missing": "Files that exist only here or could not be read",
		"file": "File", "size": "Size", "modified": "Modified", "note": "Note", "more": "more, see the CSV export",
		"smaller": "smaller version at", "seen": "files", "remembered": "remembered on",
		"foot": "Copies were confirmed by comparing SHA-256 hashes of complete files at the time above. Later changes are not covered.",
	},
	"tr": {
		"verdict.safe":       "Silmek güvenli",
		"verdict.likely":     "Muhtemelen güvenli, doğrulanmadı",
		"verdict.not_safe":   "Henüz silme",
		"verdict.incomplete": "Her şey kontrol edilemedi",
		"verdict.nothing":    "Dosya bulunamadı",

		"reason.only_here":    "{n} dosya ({size}) başka hiçbir yerde yok.",
		"reason.unverified":   "{n} dosya ({size}) okunamadı.",
		"reason.not_examined": "Diskteki {n} öğe incelenemedi.",
		"reason.quick":        "{n} dosya ({size}) sadece boyut ve ilk baytlarla karşılaştırıldı.",
		"reason.offline":      "{n} dosyanın ({size}) bilinen tek kopyası, takılı olmayan {name} diskinde.",
		"reason.unsure_disk":  "{n} dosya ({size}) {name} üzerinde, ama orası bu diskle aynı donanımda olabilir.",
		"reason.same_disk":    "{n} dosyanın ({size}) kopyası aynı fiziksel diskte ({name}). Bu klasörü silmek için sorun değil, diski silmek için yetmez.",
		"reason.trash":        "Diskteki çöp kutusu kontrol edilmedi.",
		"reason.links":        "{n} sembolik bağlantı atlandı.",

		"checked": "Kontrol edilen", "files": "dosya", "places": "Karşılaştırılan yerler", "missing": "Sadece burada olan veya okunamayan dosyalar",
		"file": "Dosya", "size": "Boyut", "modified": "Değiştirilme", "note": "Not", "more": "dosya daha, tamamı CSV dosyasında",
		"smaller": "küçük sürümü:", "seen": "dosya", "remembered": "hatırlanma tarihi",
		"foot": "Kopyalar, yukarıdaki tarihte dosyaların tamamının SHA-256 özeti karşılaştırılarak doğrulandı. Sonraki değişiklikleri kapsamaz.",
	},
}
