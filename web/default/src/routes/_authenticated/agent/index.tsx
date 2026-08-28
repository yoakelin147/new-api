import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { AgentCenter } from '@/features/agent'

export const Route = createFileRoute('/_authenticated/agent/')({
  beforeLoad: () => {
    if (useAuthStore.getState().auth.user?.role !== ROLE.AGENT)
      throw redirect({ to: '/403' })
  },
  component: AgentCenter,
})
