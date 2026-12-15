// Package schema defines the editable content model. The admin panel renders
// its forms from this definition (GET /api/schema) and the API validates every
// save against it, so a field only has to be declared once.
package schema

// Locales in display order. The first one is the default and the fallback.
var Locales = []string{"id", "en", "ar", "zh"}

const DefaultLocale = "id"

type FieldType string

const (
	String   FieldType = "string"   // single line
	Textarea FieldType = "textarea" // multi line
	Number   FieldType = "number"
	Date     FieldType = "date" // YYYY-MM-DD
	Select   FieldType = "select"
	Image    FieldType = "image" // media URL
	Boolean  FieldType = "boolean"
	List     FieldType = "list"  // repeated values of Of
	Group    FieldType = "group" // fixed set of Fields
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Field struct {
	Key       string    `json:"key"`
	Label     string    `json:"label"`
	Type      FieldType `json:"type"`
	Localized bool      `json:"localized,omitempty"`
	Required  bool      `json:"required,omitempty"`
	Help      string    `json:"help,omitempty"`
	Format    string    `json:"format,omitempty"` // string: email | url
	Options   []Option  `json:"options,omitempty"`
	Integer   bool      `json:"integer,omitempty"`
	Min       *float64  `json:"min,omitempty"`
	Max       *float64  `json:"max,omitempty"`
	MaxItems  int       `json:"maxItems,omitempty"`
	Of        *Field    `json:"of,omitempty"`
	Fields    []Field   `json:"fields,omitempty"`
	ItemLabel string    `json:"itemLabel,omitempty"` // list of groups: field shown as the item title
}

type Kind string

const (
	KindCollection Kind = "collection"
	KindSingleton  Kind = "singleton"
)

type Collection struct {
	Key         string  `json:"key"`
	Label       string  `json:"label"`
	Kind        Kind    `json:"kind"`
	Icon        string  `json:"icon"`
	Description string  `json:"description,omitempty"`
	HasSlug     bool    `json:"hasSlug,omitempty"`
	SlugHelp    string  `json:"slugHelp,omitempty"`
	TitleField  string  `json:"titleField,omitempty"`
	ImageField  string  `json:"imageField,omitempty"`
	Fields      []Field `json:"fields"`
}

type Schema struct {
	Locales       []string     `json:"locales"`
	DefaultLocale string       `json:"defaultLocale"`
	Collections   []Collection `json:"collections"`
}

func f(v float64) *float64 { return &v }

func text(key, label string, required bool) Field {
	return Field{Key: key, Label: label, Type: String, Localized: true, Required: required}
}
func long(key, label string, required bool) Field {
	return Field{Key: key, Label: label, Type: Textarea, Localized: true, Required: required}
}
func textList(key, label string, of FieldType) Field {
	return Field{Key: key, Label: label, Type: List, MaxItems: 50, Of: &Field{Key: "item", Label: label, Type: of, Localized: true, Required: true}}
}
func pageGroup(key, label string) Field {
	return Field{Key: key, Label: label, Type: Group, Fields: []Field{
		text("eyebrow", "Label kecil (eyebrow)", true),
		long("title", "Judul halaman", true),
		long("description", "Deskripsi", true),
		text("seoTitle", "Judul SEO (opsional)", false),
		long("seoDescription", "Deskripsi SEO (opsional)", false),
	}}
}

var serviceIcons = []Option{{"settings", "Gear (Settings)"}, {"scan", "Scan"}, {"activity", "Activity"}, {"leaf", "Leaf"}}
var equipmentIcons = []Option{{"wind", "Wind (aliran udara)"}, {"gauge", "Gauge (tekanan)"}, {"thermometer", "Thermometer"}, {"zap", "Zap (listrik)"}, {"audio-lines", "Audio lines (lingkungan)"}, {"scan-line", "Scan line (dokumentasi)"}}

// Definition is the content model of the Green Ridge Technics landing page.
var Definition = Schema{
	Locales:       Locales,
	DefaultLocale: DefaultLocale,
	Collections: []Collection{
		{
			Key: "company", Label: "Info Perusahaan", Kind: KindSingleton, Icon: "building",
			Description: "Nama, kontak, alamat, dan area layanan. Dipakai di footer, kontak, dan data terstruktur SEO.",
			Fields: []Field{
				{Key: "name", Label: "Nama brand", Type: String, Required: true},
				{Key: "legalName", Label: "Nama legal", Type: String, Required: true},
				{Key: "email", Label: "Email", Type: String, Format: "email", Required: true},
				{Key: "phone", Label: "Telepon", Type: String},
				long("address", "Alamat", true),
				{Key: "serviceAreas", Label: "Area layanan", Type: List, MaxItems: 20, Of: &Field{Key: "item", Label: "Area", Type: String, Required: true}},
			},
		},
		{
			Key: "home", Label: "Beranda", Kind: KindSingleton, Icon: "home",
			Description: "Foto hero dan FAQ di halaman utama.",
			Fields: []Field{
				{Key: "heroImage", Label: "Foto hero", Type: Image, Required: true},
				{Key: "faq", Label: "FAQ", Type: List, MaxItems: 20, ItemLabel: "question", Of: &Field{Key: "item", Label: "Pertanyaan", Type: Group, Fields: []Field{
					text("question", "Pertanyaan", true),
					long("answer", "Jawaban", true),
				}}},
			},
		},
		{
			Key: "profile", Label: "Tentang Kami", Kind: KindSingleton, Icon: "info",
			Description: "Profil perusahaan, visi, misi, dan sambutan direktur.",
			Fields: []Field{
				{Key: "image", Label: "Foto profil", Type: Image},
				text("eyebrow", "Label kecil", true),
				text("heading", "Judul", true),
				long("introduction", "Pengantar", true),
				long("principles", "Prinsip", true),
				long("commitment", "Komitmen", true),
				text("visionLabel", "Label visi", true),
				long("vision", "Visi", true),
				text("missionLabel", "Label misi", true),
				textList("missions", "Misi", Textarea),
				text("directorLabel", "Label sambutan direktur", true),
				text("directorTitle", "Judul sambutan", true),
				long("directorStatement", "Isi sambutan", true),
				text("directorRole", "Jabatan", true),
				{Key: "directorName", Label: "Nama direktur", Type: String, Required: true},
			},
		},
		{
			Key: "services", Label: "Layanan", Kind: KindCollection, Icon: "wrench", HasSlug: true,
			SlugHelp:   "Menjadi URL: /id/services/<slug>. Mengubah slug layanan yang sudah tayang akan mengubah URL-nya.",
			TitleField: "name", ImageField: "image",
			Description: "Empat kelompok layanan beserta halaman detailnya.",
			Fields: []Field{
				{Key: "number", Label: "Nomor tampil", Type: String, Required: true, Help: "Contoh: 01"},
				{Key: "icon", Label: "Ikon", Type: Select, Required: true, Options: serviceIcons},
				text("name", "Nama layanan", true),
				text("heading", "Judul kartu & SEO", true),
				text("tagline", "Tagline", true),
				long("description", "Deskripsi", true),
				long("seoDescription", "Deskripsi SEO (opsional)", false),
				{Key: "image", Label: "Foto", Type: Image, Required: true},
				textList("scope", "Lingkup layanan", String),
				long("deliverable", "Hasil yang diterima", true),
				{Key: "guide", Label: "Panduan layanan", Type: Group, Fields: []Field{
					long("overview", "Ringkasan", true),
					long("when", "Kapan dibutuhkan", true),
					long("process", "Proses", true),
					long("outputs", "Keluaran", true),
					long("prepare", "Yang perlu disiapkan", true),
					text("question", "Pertanyaan FAQ", true),
					long("answer", "Jawaban FAQ", true),
				}},
			},
		},
		{
			Key: "articles", Label: "Insights", Kind: KindCollection, Icon: "newspaper", HasSlug: true,
			SlugHelp:   "Menjadi URL: /id/insights/<slug>.",
			TitleField: "title", ImageField: "image",
			Description: "Artikel Green Ridge Journal.",
			Fields: []Field{
				text("title", "Judul", true),
				long("excerpt", "Ringkasan", true),
				text("category", "Kategori", true),
				{Key: "image", Label: "Foto", Type: Image, Required: true},
				{Key: "read", Label: "Waktu baca (menit)", Type: Number, Integer: true, Min: f(1), Max: f(120), Required: true},
				{Key: "publishedAt", Label: "Tanggal terbit", Type: Date},
				textList("paragraphs", "Paragraf", Textarea),
			},
		},
		{
			Key: "jobs", Label: "Lowongan", Kind: KindCollection, Icon: "briefcase", HasSlug: true,
			SlugHelp:    "Dipakai sebagai anchor: /id/careers#<slug>.",
			TitleField:  "title",
			Description: "Posisi terbuka di halaman Karier, masing-masing dengan tautan lamaran dan masa berlakunya sendiri. Kosongkan (unpublish semua) untuk menampilkan \"belum ada lowongan\".",
			Fields: []Field{
				{Key: "title", Label: "Nama posisi", Type: String, Required: true},
				{Key: "applyUrl", Label: "Tautan lamaran", Type: String, Format: "url", Required: true, Help: "Formulir atau halaman lamaran khusus posisi ini. Tujuan tombol \"Lamar\"."},
				{Key: "datePosted", Label: "Tanggal diposting", Type: Date, Required: true, Help: "Dipakai di data JobPosting Google."},
				{Key: "validThrough", Label: "Berlaku sampai", Type: Date, Required: true, Help: "Hari terakhir lamaran diterima. Dipakai di data JobPosting Google."},
				long("summary", "Ringkasan", true),
				text("experience", "Pengalaman", true),
				{Key: "monthsOfExperience", Label: "Pengalaman minimum (bulan)", Type: Number, Integer: true, Min: f(0), Max: f(600)},
				textList("tags", "Tag", String),
				textList("responsibilities", "Tanggung jawab", Textarea),
				textList("qualifications", "Kualifikasi", Textarea),
				textList("advantages", "Nilai tambah", Textarea),
			},
		},
		{
			Key: "gallery", Label: "Galeri", Kind: KindCollection, Icon: "images",
			TitleField: "title", ImageField: "image",
			Description: "Foto di halaman Galeri.",
			Fields: []Field{
				{Key: "image", Label: "Foto", Type: Image, Required: true},
				text("title", "Judul", true),
				{Key: "category", Label: "Kategori", Type: Select, Required: true, Options: []Option{{"facilities", "Fasilitas"}, {"engineering", "Engineering"}}},
			},
		},
		{
			Key: "equipment", Label: "Peralatan", Kind: KindCollection, Icon: "gauge",
			TitleField:  "name",
			Description: "Kategori instrumen di halaman Peralatan.",
			Fields: []Field{
				{Key: "icon", Label: "Ikon", Type: Select, Required: true, Options: equipmentIcons},
				text("name", "Nama kategori", true),
				long("detail", "Deskripsi", true),
				text("examples", "Contoh instrumen", true),
			},
		},
		{
			Key: "pages", Label: "Judul Halaman & SEO", Kind: KindSingleton, Icon: "file-text",
			Description: "Judul hero dan meta SEO tiap halaman.",
			Fields: []Field{
				{Key: "home", Label: "Beranda (SEO)", Type: Group, Fields: []Field{
					text("seoTitle", "Judul SEO", true),
					long("seoDescription", "Deskripsi SEO", true),
				}},
				pageGroup("about", "Tentang Kami"),
				pageGroup("services", "Layanan"),
				pageGroup("insights", "Insights"),
				pageGroup("gallery", "Galeri"),
				pageGroup("tools", "Peralatan"),
				pageGroup("certifications", "Kualitas & Kompetensi"),
				pageGroup("careers", "Karier"),
				pageGroup("contact", "Kontak"),
				pageGroup("privacy", "Privasi"),
			},
		},
	},
}

func Find(key string) (Collection, bool) {
	for _, c := range Definition.Collections {
		if c.Key == key {
			return c, true
		}
	}
	return Collection{}, false
}
