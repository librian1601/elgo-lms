import { cn } from '../../../components/ui/index.ts'
import type { WidgetProps } from '../types.ts'

const HEIGHT_CLASSES: Readonly<Record<WidgetProps<'spacer_divider'>['height'], string>> = {
  sm: 'h-4',
  md: 'h-10',
  lg: 'h-20',
}

export function SpacerDivider({ props }: { readonly props: WidgetProps<'spacer_divider'> }) {
  return (
    <div className={cn('flex items-center', HEIGHT_CLASSES[props.height])}>
      {props.show_divider && <hr className="w-full border-border" />}
    </div>
  )
}
