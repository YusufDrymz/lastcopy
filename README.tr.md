# lastcopy

**Bu diski silebilir miyim?**

Çekmecede eski bir disk var. İçindeki her şeyi yıllar önce bir yere kopyaladığından neredeyse eminsin. O "neredeyse" yüzünden disk hâlâ çekmecede.

lastcopy o diskteki her dosyayı gösterdiğin yerlerle karşılaştırır ve başka hiçbir yerde olmayanları listeler.

![lastcopy sadece eski diskte olan dosyaları buluyor](docs/demo.gif)

[English](README.md)

## Ne yapar

1. Silmek istediğin diski (ya da klasörü) seçersin.
2. Kopyaların olabileceği yerleri seçersin: bu bilgisayar, diğer diskler, NAS, Google Takeout dosyası ya da daha önce taktığın bir disk.
3. Cevabı alırsın: **silmek güvenli** ya da silersen kaybolacak dosyaların tam listesi.
4. O dosyaları tek tıkla güvenli bir yere kopyalarsın. Her kopya geri okunup doğrulanır.

Kopya dosya bulan programlar iki tane olanı gösterir. Bu, tek kalanı gösterir.

lastcopy hiçbir diskte hiçbir şeyi silmez. İnternetsiz çalışır: hesap yok, ağ isteği yok, veri toplama yok.

## Kurulum

macOS ve Linux:

```sh
brew install yusufdrymz/tap/lastcopy
```

Windows'ta veya Homebrew kullanmadan: [sürümler sayfasından](https://github.com/YusufDrymz/lastcopy/releases) sistemine uygun dosyayı indirip aç. Dosyalar imzalı değil. Windows SmartScreen uyarısı gösterebilir, macOS ise ilk açılışı engeller; Sistem Ayarları, Gizlilik ve Güvenlik bölümünden izin vermen gerekir.

Go 1.26 veya üstüyle:

```sh
go install github.com/YusufDrymz/lastcopy/cmd/lastcopy@latest
```

Sonra `lastcopy` yaz. Tarayıcında açılır ve sadece kendi bilgisayarından erişilir. Arayüz Türkçe ve İngilizce.

## "Güvenli" ne demek

Burada yanılmak birinin fotoğraflarına mal olur. O yüzden "güvenli" sözünün anlamı dar: diskteki her dosya baştan sona okundu ve başka bir yerde SHA-256 özeti aynı olan bir dosya da baştan sona okundu. Cevaptan hemen önce iki tarafta da bir şeyin yer değiştirmediğini veya değişmediğini yeniden kontrol eder. İsim, tarih ve boyut tek başına asla yetmez.

Şu durumlarda "güvenli" demez:

- tek bir dosya ya da klasör bile okunamadıysa veya kontrol sırasında değiştiyse
- kopya **aynı fiziksel diskin** başka bir bölümünde veya APFS biriminde duruyorsa
- tek kopya şu an takılı olmayan bir diskteyse. "Muhtemelen güvenli" der ve hangi diski takman gerektiğini söyler
- iki birimin aynı donanımda olup olmadığını anlayamadıysa
- dosyaları tam okumayan hızlı bakışı kullandıysan

Şunları kopya saymaz:

- çöp kutusundaki dosyalar
- sabit ve sembolik bağlantılar
- iCloud ve OneDrive'da olup bilgisayara indirilmemiş dosyalar
- aynı diskin eski kaydı
- fotoğrafın küçültülmüş ya da yeniden sıkıştırılmış hali. Bunu aslının yanında ipucu olarak gösterir, kararı sen verirsin

## Hatırlanan diskler

lastcopy bir diski bir kez okuyup içindekilerin listesini saklayabilir. Sonra Mavi WD kutusundan çıkmadan "bu dosya Mavi WD'de de var" diyebilir.

## Komut satırı

```sh
lastcopy check /Volumes/EskiDisk ~ /Volumes/Yedek
lastcopy check /Volumes/EskiDisk ~ --photos --rescue-to ~/Documents
lastcopy remember /Volumes/MaviWD --name "Mavi WD"
lastcopy check /Volumes/EskiDisk ~ --remembered all --csv dosyalar.csv
```

`check` güvenliyse 0, sadece orada olan dosya varsa 1, doğrulanamadıysa 2, hata olursa 3 koduyla çıkar.

## Bilmekte fayda var

- **Hızı** yavaş olan diskin belirler, çünkü olası kopyalar baştan sona okunur. Eşi olması mümkün olmayan dosyalar ilk anlarda bulunur ve gerisi okunurken gösterilir. Yarıda durdurabilirsin: değişmeyen dosyaların özetleri bir gün saklanır, sonraki çalıştırma kaldığı yerden devam eder.
- **macOS** Resimler ya da Belgeler klasörü için izin isteyebilir. Klasör yine okunamıyorsa terminale Tam Disk Erişimi ver.
- **Kapsam dışı:** Finder etiketleri, genişletilmiş öznitelikler, resource fork ve NTFS alternatif akışları gibi ek dosya bilgileri, Time Machine yedeklerinde arama, "küçük sürüm" aramasında HEIC ve RAW fotoğraflar (birebir kopyaları her dosya gibi bulunur) ve elle eklenmedikçe adı `takeout-*` olmayan `.tar.gz` dosyaları.
- Diskteki çöp kutusu ve sistemin kendi dizin dosyaları atlanır, sonuçta bu belirtilir.

## Lisans

MIT
