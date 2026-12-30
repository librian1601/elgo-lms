import type { DndTranslationDictionary } from './dnd.id.ts'

/** Drag and drop (shared/dnd) and arranging the syllabus. */
export const dndEnMessages: DndTranslationDictionary = {
  'dnd.handle': 'Drag {title}',
  'dnd.handleRole': 'drag handle',
  'dnd.instructions':
    'Press Space or Enter to pick up the item. Move it with the arrow keys, press Space or Enter again to drop it, or Escape to cancel.',
  'dnd.place': 'position {position} of {total}',
  'dnd.placeIn': 'position {position} of {total} in {container}',
  'dnd.pickedUp': '{title} picked up from {place}.',
  'dnd.moved': '{title} is at {place}.',
  'dnd.dropped': '{title} dropped at {place}.',
  'dnd.cancelled': 'Move cancelled. {title} stays at {place}.',

  'course.syllabus.moveMenu': 'Order options for {title}',
  'course.syllabus.moveUp': 'Move up',
  'course.syllabus.moveDown': 'Move down',
  'course.syllabus.moveTo': 'Move to section…',
  'course.syllabus.moveTitle': 'Move to another section',
  'course.syllabus.moveSubmit': 'Move',
  'course.syllabus.targetSection': 'Target section',
  'course.syllabus.targetPlace': 'Place in the target section',
  'course.syllabus.placeStart': 'At the start',
  'course.syllabus.placeEnd': 'At the end',
  'course.syllabus.emptySection': 'This section is empty. Drag an activity here.',
  'course.syllabus.notSaved': 'The order was restored because the change was not saved.',
}
