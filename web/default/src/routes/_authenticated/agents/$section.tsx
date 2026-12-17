import { z } from 'zod'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { isAdminRole, ROLE } from '@/lib/roles'
import { AgentCenter } from '@/features/agents'
import { CreditLedger } from '@/features/agents/credit-ledger'
import { OrganizationDashboard } from '@/features/agents/organization-dashboard'
import { CostStatistics } from '@/features/cost-statistics'

const organizationSections = [
  'dashboard',
  'customers',
  'pricing',
  'transfers',
  'logs',
  'customer-bills',
  'billing',
] as const
const sectionSchema = z.enum(organizationSections)

export const Route = createFileRoute('/_authenticated/agents/$section')({
  validateSearch: z.object({
    agentId: z.number().int().positive().optional().catch(undefined),
  }),
  beforeLoad: ({ params }) => {
    const role = useAuthStore.getState().auth.user?.role
    const admin = isAdminRole(role)
    if (role !== ROLE.AGENT && !admin) throw redirect({ to: '/403' })
    if (
      !sectionSchema.safeParse(params.section).success ||
      (admin && !['billing', 'transfers'].includes(params.section))
    )
      throw redirect({ to: '/agents' })
    if (params.section === 'logs')
      throw redirect({
        to: '/usage-logs/$section',
        params: { section: 'common' },
        search: { organization: true },
      })
  },
  component: OrganizationPage,
})

function OrganizationPage() {
  const { section } = Route.useParams()
  const { agentId } = Route.useSearch()
  const viewer = useAuthStore((state) => state.auth.user?.id)
  if (section === 'dashboard') return <OrganizationDashboard key={viewer} />
  if (section === 'transfers')
    return <CreditLedger key={agentId} initialAgentId={agentId} />
  if (section === 'billing')
    return <CostStatistics initialSubject='reconciliation' agentId={agentId} />
  if (section === 'customer-bills')
    return <CostStatistics initialSubject='managed' />
  if (section === 'customers' || section === 'pricing')
    return <AgentCenter key={section} section={section} />
  return null
}
