import { QueryClientProvider } from '@tanstack/react-query'
import { useEffect } from 'react'
import { queryClient } from './api/queryClient.ts'
import { bootstrapAuth } from './core/auth/index.ts'
import { I18nProvider } from './core/i18n/index.ts'
import { AppRouter } from './core/router/AppRouter.tsx'
import { ThemeProvider } from './core/theme/index.ts'

function AuthBootstrap() {
  useEffect(() => {
    void bootstrapAuth()
  }, [])

  return <AppRouter />
}

function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <I18nProvider>
        <ThemeProvider defaultMode="light">
          <AuthBootstrap />
        </ThemeProvider>
      </I18nProvider>
    </QueryClientProvider>
  )
}

export default App
