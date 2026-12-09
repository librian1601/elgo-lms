import { useMutation } from '@tanstack/react-query'
import { useTheme } from '../../../core/theme/index.ts'
import type {
  ThemeConfig,
  ThemeLogoUploadResponse,
  UpdateThemeRequest,
} from '../../../core/theme/index.ts'
import { resetTheme, updateTheme, uploadThemeLogo } from '../api.ts'

export function useThemeMutations() {
  const { syncTheme } = useTheme()

  const save = useMutation<ThemeConfig, Error, UpdateThemeRequest>({
    mutationFn: updateTheme,
    onSuccess: (saved) => {
      syncTheme(saved)
    },
  })

  const reset = useMutation<ThemeConfig, Error, void>({
    mutationFn: resetTheme,
    onSuccess: (defaults) => {
      syncTheme(defaults)
    },
  })

  const uploadLogo = useMutation<ThemeLogoUploadResponse, Error, File>({
    mutationFn: uploadThemeLogo,
  })

  return { save, reset, uploadLogo }
}
