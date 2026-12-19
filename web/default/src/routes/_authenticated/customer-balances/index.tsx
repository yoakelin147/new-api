import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { CustomerBalances } from '@/features/customer-balances'

export const Route = createFileRoute('/_authenticated/customer-balances/')({
  beforeLoad: () => {
    if (useAuthStore.getState().auth.user?.role !== ROLE.SALES) {
      throw redirect({ to: '/403' })
    }
  },
  component: CustomerBalances,
})
