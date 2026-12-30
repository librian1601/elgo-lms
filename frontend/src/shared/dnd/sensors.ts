import { KeyboardSensor, PointerSensor, TouchSensor, useSensor, useSensors } from '@dnd-kit/core'
import type { PointerSensorOptions, SensorDescriptor, SensorOptions } from '@dnd-kit/core'
import { sortableKeyboardCoordinates } from '@dnd-kit/sortable'
import type { PointerEvent } from 'react'

/** Pixels the pointer travels before a press on a handle becomes a drag. */
const POINTER_DISTANCE = 6
/** A finger rests this long before it drags, so that swipes still scroll. */
const TOUCH_DELAY_MS = 180
const TOUCH_TOLERANCE = 8

/**
 * The pointer sensor for mouse and pen. Fingers also send pointer events, and
 * would start a drag here before the touch sensor's delay is over.
 */
class MouseAndPenSensor extends PointerSensor {
  static override activators = PointerSensor.activators.map(({ eventName, handler }) => ({
    eventName,
    handler: (event: PointerEvent, options: PointerSensorOptions) =>
      event.nativeEvent.pointerType !== 'touch' && handler(event, options),
  }))
}

/** How drags start everywhere in the app: mouse, pen, touch and keyboard. */
export function useDndSensors(reducedMotion = false): SensorDescriptor<SensorOptions>[] {
  return useSensors(
    useSensor(MouseAndPenSensor, { activationConstraint: { distance: POINTER_DISTANCE } }),
    useSensor(TouchSensor, {
      activationConstraint: { delay: TOUCH_DELAY_MS, tolerance: TOUCH_TOLERANCE },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
      scrollBehavior: reducedMotion ? 'auto' : 'smooth',
    }),
  )
}
