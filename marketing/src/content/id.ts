import type { SiteCopy } from "./types";
import { presetQueries, queryWire } from "./shared";

const presetLabels = [
  "Ada stok, termurah dulu",
  "Harga 80000 ke atas, 3 sekaligus",
  "Stok menipis",
];

export const id: SiteCopy = {
  meta: {
    title: "OpenSheet: ubah Google Sheets jadi JSON API",
    description:
      "Publikasikan tab Google Sheets sebagai JSON API. Filter, urutkan, dan tulis baris dengan kunci terbatas. Hanya melihat file pilihan Anda.",
    ogTitle: "Spreadsheet Anda jadi backend",
    ogDescription:
      "Publikasikan tab Google Sheets sebagai JSON API. Filter, urutkan, dan tulis baris dengan kunci terbatas. Hanya melihat file pilihan Anda.",
  },
  nav: {
    links: [
      { label: "Cara kerja", href: "#how-it-works" },
      { label: "Query", href: "#query" },
      { label: "Penulisan", href: "#writes" },
      { label: "FAQ", href: "#faq" },
    ],
    cta: "Mulai",
    themeLabel: "Ganti tema",
    pauseLabel: "Jeda animasi",
    playLabel: "Putar animasi",
    languageLabel: "Bahasa",
    githubLabel: "OpenSheet di GitHub",
    menuLabel: "Menu",
    skipLabel: "Langsung ke konten",
    localeLabel: "English",
  },
  hero: {
    eyebrow: "Gratis dan open source",
    headline: "Spreadsheet Anda jadi backend",
    phrases: ["untuk website Anda", "untuk formulir pesanan", "untuk aplikasi Anda"],
    sub: "Simpan produk, stok, dan pesanan di Google Sheets. OpenSheet mengubah satu tab menjadi JSON API yang bisa dibaca website Anda dan ditulis oleh formulir Anda.",
    primaryCta: "Publikasikan tab pertama",
    secondaryCta: "Lihat contoh query",
    chips: ["Gratis saat peluncuran", "Apache‑2.0", "Hosted atau pasang sendiri"],
    caption: "tab products → JSON",
  },
  plugIn: {
    eyebrow: "01 / Cara kerja",
    title: "Dari sheet ke API dalam tiga langkah",
    steps: [
      {
        title: "Hubungkan Google.",
        body: "Pilih spreadsheet yang ingin Anda bagikan. OpenSheet hanya melihat file itu.",
      },
      {
        title: "Publikasikan tab.",
        body: "Beri nama singkat untuk URL-nya. Aktifkan penulisan jika formulir perlu menambah baris.",
      },
      {
        title: "Ambil baris Anda.",
        body: "Panggil URL dengan kunci Anda dan terima barisnya sebagai JSON.",
      },
    ],
  },
  query: {
    eyebrow: "02 / Query",
    title: "Ambil hanya baris yang Anda perlukan.",
    body: "Filter, urutkan, dan atur halaman lewat parameter URL biasa: produk yang masih ada stoknya, termurah dulu, 20 sekaligus. Salah ketik mengembalikan error 400, bukan seluruh tab.",
    operatorsLabel: "Operator",
    presetLabel: "Contoh query",
    note: "Semua nilai dikembalikan sebagai string. Tambahkan num. atau date. untuk membandingkannya sebagai angka atau tanggal.",
    ...queryWire,
    operators: [...queryWire.operators],
    presets: presetQueries.map((p, i) => ({
      ...p,
      matched: [...p.matched],
      expected: [...p.expected],
      label: presetLabels[i]!,
    })),
  },
  writes: {
    eyebrow: "03 / Penulisan",
    title: "Formulir Anda bisa menulis ke sheet.",
    body: "Izinkan penulisan di satu tab dan formulir pesanan Anda bisa menambah baris. Pembaruan hanya mengubah kolom yang Anda kirim. Percobaan ulang dengan Idempotency‑Key yang sama hanya menulis sekali, dan pembaruan dengan ETag baris berhenti jika orang lain sudah mengubah baris itu.",
    deletes: "Penghapusan memerlukan kolom deleted_at, jadi barisnya tetap ada di sheet Anda.",
  },
  keys: {
    eyebrow: "04 / Kunci",
    title: "Satu kunci untuk tiap tugas.",
    body: "Beri website Anda kunci baca saja dan formulir pesanan kunci tulis. Batasi tiap kunci ke sheet yang diperlukan, dan cabut kapan saja. Kunci kedaluwarsa paling lama dalam satu tahun, dan OpenSheet hanya menyimpan hash-nya.",
  },
  caching: {
    eyebrow: "05 / Cache",
    title: "Halaman cepat, kuota Google lebih awet.",
    body: "Pembacaan diambil dari snapshot yang segar selama 30 detik, atau waktu yang Anda atur per sheet. Baru mengubah harga? Bersihkan cache, dan pembacaan berikutnya diambil dari Google.",
  },
  trust: {
    eyebrow: "06 / Data Anda",
    title: "Kami hanya melihat file yang Anda pilih.",
    body: "OpenSheet hanya meminta akses ke file yang Anda pilih dan alamat email Anda. Isi Drive lainnya tetap tertutup. Pakai service account? Bagikan hanya sheet yang Anda mau.",
    scopes: ["drive.file", "email"],
  },
  openSource: {
    eyebrow: "07 / Open source",
    title: "Jalankan sendiri.",
    body: "OpenSheet open source dengan lisensi Apache‑2.0. Pakai versi hosted, atau jalankan satu image Docker dengan satu database.",
    license: "Apache-2.0",
    githubLabel: "Lihat di GitHub",
    cloud: {
      title: "Pakai versi hosted",
      body: "Masuk, hubungkan Google, lalu publikasikan tab pertama Anda.",
      cta: "Publikasikan tab pertama",
      points: ["Tanpa instalasi", "Pembaruan kami yang urus", "Gratis saat peluncuran"],
    },
    self: {
      title: "Pasang sendiri",
      body: "Satu image Docker atau satu binary melayani konsol dan API sekaligus.",
      docker: "Image Docker",
      binary: "Satu binary",
      binaryLink: "Unduh dari Releases",
      db: "SQLite untuk mencoba, Postgres untuk produksi.",
      deployLabel: "Panduan deployment",
      googleLinkLabel: "Siapkan akses Google",
      docsLabel: "Dokumentasi",
      skillLine: "Membangun dengan agen coding? Berikan skill opensheet-api.",
      skillLink: "skill opensheet-api",
    },
  },
  pricing: { tag: "Harga", body: "Gratis saat peluncuran. Kami kabari sebelum ada perubahan." },
  faq: {
    eyebrow: "08 / FAQ",
    title: "Pertanyaan",
    items: [
      {
        q: "Apakah harus bisa coding?",
        a: "Tidak untuk memublikasikan tab. Memakai URL di website perlu panggilan fetch, yang bisa dilakukan sebagian besar tools no-code.",
      },
      {
        q: "Kenapa tidak membuat web app Apps Script saja?",
        a: "Bisa saja. OpenSheet menyediakan bagian yang biasanya harus Anda tulis dan rawat sendiri: filter dan urutan lewat URL, cache per sheet, kunci yang dibatasi ke sheet tertentu dan punya masa berlaku, serta percobaan ulang yang tidak menambah baris dua kali.",
      },
      {
        q: "Apa yang bisa dilihat OpenSheet di Google Drive saya?",
        a: "Hanya spreadsheet yang Anda pilih, atau yang Anda bagikan ke service account. Isi Drive lainnya tidak terlihat oleh OpenSheet.",
      },
      {
        q: "Seberapa banyak trafik yang sanggup ditangani?",
        a: "Google Sheets punya kuota per menit, jadi OpenSheet cocok untuk aplikasi kecil, prototipe, dan tools internal. Cache dan balasan ETag (304) membuat sebagian besar pembacaan tidak sampai ke Google. Data Anda tetap di sheet milik Anda.",
      },
      {
        q: "Apakah sheet saya perlu format khusus?",
        a: "Judul kolom di baris 1 dan satu kolom id, serta kolom deleted_at jika Anda ingin bisa menghapus. OpenSheet bisa menambahkan kolom id untuk Anda.",
      },
      { q: "Apakah gratis?", a: "Ya, saat peluncuran. Kami kabari sebelum ada perubahan." },
      {
        q: "Bisakah saya pasang sendiri?",
        a: "Bisa. OpenSheet open source dengan lisensi Apache‑2.0:",
      },
    ],
  },
  finalCta: { title: "Jadikan sheet Anda API hari ini.", cta: "Publikasikan tab pertama" },
  footer: {
    tagline:
      "OpenSheet mengubah tab Google Sheets menjadi JSON API. Pilih tab, publikasikan, lalu baca dan tulis baris dari website atau aplikasi Anda dengan kunci terbatas.",
    columnTitles: { apps: "Aplikasi", legal: "Legal", resources: "Sumber" },
    terms: "Ketentuan",
    privacy: "Privasi",
    github: "GitHub",
    copyright: `© ${__BUILD_YEAR__} altalune.id`,
  },
  mocks: {
    heroAlt: "Baris spreadsheet berubah menjadi respons JSON, diambil dengan kunci baca saja",
    queryAlt: "Contoh data di tab products",
    writeAlt: "Formulir menambah baris ke tab yang bisa ditulis dan menerima 201",
    keysAlt: "Kunci baru dengan akses baca saja, ditampilkan sekali",
    cacheAlt: "Membersihkan cache membuat pembacaan berikutnya diambil dari Google",
    trustAlt: "Pemilih Google dengan satu spreadsheet dipilih, akses hanya ke file itu",
    pickFromDrive: "Pilih dari Google Drive",
    writable: "Bisa ditulis",
    fromCache: "dari cache",
    fromGoogle: "diambil dari Google",
    purge: "Bersihkan cache",
    shownOnce: "Ditampilkan sekali",
    keyName: "Website (baca saja)",
    keyExpires: "Kedaluwarsa dalam 1 tahun",
    submit: "Tambah baris",
    files: [
      { name: "Stok toko", picked: true },
      { name: "Gaji 2026", picked: false },
      { name: "Anggaran keluarga", picked: false },
    ],
    access: "Akses: hanya file ini",
    ttl: "TTL 30 dtk",
  },
};
