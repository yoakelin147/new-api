import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { isAdminRole, ROLE } from '@/lib/roles'
import { AgentCenter } from '@/features/agents'
import { OrganizationOverview } from '@/features/agents/organization-overview'

export const Route = createFileRoute('/_authenticated/agents/')({
  beforeLoad: () => {
    const role = useAuthStore.getState().auth.user?.role
    if (role !== ROLE.AGENT && !isAdminRole(role))
      throw redirect({ to: '/403' })
  },
  component: AgentsHome,
})

function AgentsHome() {
  const user = useAuthStore((state) => state.auth.user)
  return user?.role === ROLE.AGENT ? (
    <OrganizationOverview key={user.id} />
  ) : (
    <AgentCenter />
  )
}
