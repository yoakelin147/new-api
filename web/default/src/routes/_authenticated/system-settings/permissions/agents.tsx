import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { AgentManagement } from '@/features/agent/admin'

export const Route = createFileRoute(
  '/_authenticated/system-settings/permissions/agents'
)({
  beforeLoad: () => {
    if ((useAuthStore.getState().auth.user?.role ?? ROLE.GUEST) < ROLE.ADMIN)
      throw redirect({ to: '/403' })
  },
  component: AgentManagement,
})
