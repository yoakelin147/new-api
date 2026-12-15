import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { isAdminRole, ROLE } from '@/lib/roles'
import { AgentCenter } from '@/features/agents'

export const Route = createFileRoute('/_authenticated/agents/')({
  beforeLoad: () => {
    const role = useAuthStore.getState().auth.user?.role
    if (role !== ROLE.AGENT && !isAdminRole(role))
      throw redirect({ to: '/403' })
  },
  component: AgentCenter,
})
