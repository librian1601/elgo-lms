/** Drag and drop (shared/dnd) and arranging the syllabus. */
export const dndIdMessages = {
  'dnd.handle': 'Geser {title}',
  'dnd.handleRole': 'pegangan geser',
  'dnd.instructions':
    'Tekan Spasi atau Enter untuk mengangkat item. Geser dengan tombol panah, tekan Spasi atau Enter lagi untuk melepasnya, atau Escape untuk membatalkan.',
  'dnd.place': 'posisi {position} dari {total}',
  'dnd.placeIn': 'posisi {position} dari {total} di {container}',
  'dnd.pickedUp': '{title} diangkat dari {place}.',
  'dnd.moved': '{title} berada di {place}.',
  'dnd.dropped': '{title} dilepas di {place}.',
  'dnd.cancelled': 'Pemindahan dibatalkan. {title} tetap di {place}.',

  'course.syllabus.moveMenu': 'Opsi urutan untuk {title}',
  'course.syllabus.moveUp': 'Naikkan',
  'course.syllabus.moveDown': 'Turunkan',
  'course.syllabus.moveTo': 'Pindahkan ke bagian…',
  'course.syllabus.moveTitle': 'Pindahkan ke bagian lain',
  'course.syllabus.moveSubmit': 'Pindahkan',
  'course.syllabus.targetSection': 'Bagian tujuan',
  'course.syllabus.targetPlace': 'Letak di bagian tujuan',
  'course.syllabus.placeStart': 'Paling awal',
  'course.syllabus.placeEnd': 'Paling akhir',
  'course.syllabus.emptySection': 'Bagian ini masih kosong. Seret aktivitas ke sini.',
  'course.syllabus.notSaved': 'Urutan dikembalikan karena perubahan belum tersimpan.',
} as const

export type DndTranslationDictionary = Readonly<Record<keyof typeof dndIdMessages, string>>
