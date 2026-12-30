package site

// DefaultHomepageLayout is the built-in home page as a layout, the start for
// one of the administrator's own. Its texts are those of the frontend
// (core/i18n/locales, home.* and catalog.*) in Indonesian, or in English for
// every other language of the portal.
func DefaultHomepageLayout(locale Locale) HomepageLayout {
	text := func(indonesian, english string) string {
		if locale == LocaleID {
			return indonesian
		}
		return english
	}
	single := func(id string, widget HomepageWidget) HomepageSection {
		return HomepageSection{
			ID: id, Layout: "1-col", Surface: "default",
			Columns: []HomepageColumn{{Widgets: []HomepageWidget{widget}}},
		}
	}

	hero := HomepageWidget{ID: "hero", Type: WidgetHeroBanner, Props: &HomepageHero{
		Title: text("Ruang belajar terpadu untuk seluruh kegiatan akademik.", "A unified learning space for every academic activity."),
		Subtitle: text(
			"Akses bahan ajar, kumpulkan tugas tepat waktu, ikuti ujian realtime yang andal, dan pantau perkembangan nilai dalam satu portal institusi yang tenang dan mudah dibaca.",
			"Access course materials, submit assignments on time, take resilient realtime exams, and track grades inside one calm institutional portal."),
		PrimaryCTALabel: text("Masuk", "Sign in"), PrimaryCTAHref: "/login",
		SecondaryCTALabel: text("Jelajahi katalog", "Browse catalog"), SecondaryCTAHref: "/courses",
		Alignment: "split",
	}}
	courses := HomepageWidget{ID: "featured-courses", Type: WidgetFeaturedCourses, Props: &HomepageCourses{
		Title:     text("Katalog kelas publik", "Public course catalog"),
		Subtitle:  text("Kelas terbaru yang terbuka untuk dilihat tanpa masuk.", "Recently published courses open to explore before signing in."),
		Limit:     6,
		EmptyText: text("Belum ada kelas publik yang diterbitkan.", "No public courses have been published yet."),
	}}
	announcements := HomepageWidget{ID: "announcements", Type: WidgetAnnouncements, Props: &HomepageAnnouncements{
		Title: text("Pengumuman akademik", "Academic announcements"), Limit: 5, ShowExcerpt: true,
	}}
	agenda := HomepageWidget{ID: "agenda", Type: WidgetAcademicAgenda, Props: &HomepageAgenda{
		Title: text("Agenda akademik", "Academic agenda"), ShowTermBanner: true, ShowUpcomingAgenda: true, AgendaLimit: 6,
	}}
	services := HomepageWidget{ID: "services", Type: WidgetFeatureCards, Props: &HomepageFeatures{
		Title: text("Layanan utama portal", "Core portal services"),
		Subtitle: text(
			"Dirancang untuk ritme belajar harian di sekolah maupun kampus, dari penyampaian materi hingga penilaian akhir.",
			"Built for everyday school and university rhythms, from structured coursework to final assessment."),
		Columns: 2,
		Items: []HomepageFeature{
			{Icon: "book-open", Title: text("Kelas", "Courses"), Description: text(
				"Ruang belajar terstruktur per mata pelajaran lengkap dengan silabus, bahan bacaan, dan arsip pertemuan.",
				"Structured course workspaces complete with syllabus, reading materials, and session archives.")},
			{Icon: "clipboard-list", Title: text("Tugas", "Assignments"), Description: text(
				"Pengumpulan berkas atau esai terjadwal dengan catatan revisi langsung serta status ketepatan waktu.",
				"Scheduled file or essay submissions with direct feedback notes and timeliness tracking.")},
			{Icon: "timer", Title: text("Ujian Realtime", "Realtime Exams"), Description: text(
				"Sesi evaluasi berwaktu dengan penyimpanan jawaban otomatis yang tangguh saat lonjakan peserta.",
				"Timed assessments with automatic answer saving built to stay steady during peak traffic.")},
			{Icon: "award", Title: text("Nilai", "Gradebook"), Description: text(
				"Rekap capaian belajar yang transparan dari bobot tugas hingga ujian akhir dalam satu buku nilai.",
				"Transparent progress summaries from weighted assignments to final exams in one gradebook.")},
		},
	}}

	return HomepageLayout{SchemaVersion: LayoutSchemaVersion, Sections: []HomepageSection{
		single("section-hero", hero),
		single("section-courses", courses),
		{
			ID: "section-news", Layout: "2-col-66-33", Surface: "default",
			Columns: []HomepageColumn{{Widgets: []HomepageWidget{announcements}}, {Widgets: []HomepageWidget{agenda}}},
		},
		single("section-services", services),
	}}
}
