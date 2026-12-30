import { MeasuringStrategy, defaultDropAnimationSideEffects } from '@dnd-kit/core'
import type { DropAnimation, MeasuringConfiguration } from '@dnd-kit/core'

/** Measured all the time: items change lists, and so both lists change height. */
export const DND_MEASURING: MeasuringConfiguration = {
  droppable: { strategy: MeasuringStrategy.Always },
}

export const DROP_ANIMATION: DropAnimation = {
  duration: 180,
  sideEffects: defaultDropAnimationSideEffects({ styles: { active: { opacity: '0' } } }),
}
