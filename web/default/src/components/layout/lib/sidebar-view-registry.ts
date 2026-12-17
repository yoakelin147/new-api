/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { type TFunction } from 'i18next'
import {
  Building2,
  ChartColumnIncreasing,
  Users,
  Tags,
  FileText,
  ReceiptText,
  Wallet,
  Scale,
} from 'lucide-react'
import { ROLE } from '@/lib/roles'
import { SYSTEM_SETTINGS_VIEW } from '../config/system-settings.config'
import type { NavGroup, SidebarView } from '../types'

/**
 * Registered nested sidebar views.
 *
 * Each entry describes a contextual sidebar that replaces the root
 * navigation when the user enters that workspace (Vercel-style
 * "drill-in" pattern). Add new entries here to register a new view.
 *
 * Match priority is array order; the first matching `pathPattern` wins.
 */
const ORGANIZATION_VIEW: SidebarView = {
  id: 'organization',
  pathPattern: /^\/agents(\/|$)/,
  parent: { to: '/dashboard/overview', label: 'Back to Dashboard' },
  getNavGroups: (t, role) => {
    if (role != null && role >= ROLE.ADMIN) {
      return [
        {
          title: t('Admin'),
          items: [
            {
              title: t('Resellers'),
              url: '/agents',
              icon: Users,
              activeUrls: ['/agents/'],
            },
            {
              title: t('Credit ledger'),
              url: '/agents/transfers',
              icon: Wallet,
              activeUrls: ['/agents/transfers/'],
            },
            {
              title: t('Platform reconciliation'),
              url: '/agents/billing',
              icon: Scale,
              activeUrls: ['/agents/billing/'],
            },
          ],
        },
      ]
    }
    if (role != null && role !== ROLE.AGENT) return []
    return [
      {
        title: t('My Organization'),
        items: [
          {
            title: t('Organization overview'),
            url: '/agents',
            icon: Building2,
            activeUrls: ['/agents/'],
          },
          {
            title: t('Dashboard'),
            url: '/agents/dashboard',
            icon: ChartColumnIncreasing,
            activeUrls: ['/agents/dashboard/'],
          },
        ],
      },
      {
        title: t('Management'),
        items: [
          {
            title: t('Customer management'),
            url: '/agents/customers',
            icon: Users,
            activeUrls: ['/agents/customers/'],
          },
          {
            title: t('Pricing management'),
            url: '/agents/pricing',
            icon: Tags,
            activeUrls: ['/agents/pricing/'],
          },
          {
            title: t('Credit ledger'),
            url: '/agents/transfers',
            icon: Wallet,
            activeUrls: ['/agents/transfers/'],
          },
          {
            title: t('Usage Logs'),
            url: '/agents/logs',
            icon: FileText,
            activeUrls: ['/usage-logs/common', '/usage-logs/common/'],
          },
          {
            title: t('Customer bills'),
            url: '/agents/customer-bills',
            icon: ReceiptText,
            activeUrls: ['/agents/customer-bills/'],
          },
          {
            title: t('Platform reconciliation'),
            url: '/agents/billing',
            icon: Scale,
            activeUrls: ['/agents/billing/'],
          },
        ],
      },
    ]
  },
}

const SIDEBAR_VIEWS: readonly SidebarView[] = [
  SYSTEM_SETTINGS_VIEW,
  ORGANIZATION_VIEW,
]

/**
 * Resolve the active nested view for the given path.
 *
 * @returns Matching {@link SidebarView}, or `null` when the root
 *          navigation should be displayed.
 */
export function resolveSidebarView(
  pathname: string,
  organization = false
): SidebarView | null {
  if (organization && /^\/usage-logs\/common\/?$/.test(pathname))
    return ORGANIZATION_VIEW
  return SIDEBAR_VIEWS.find((view) => view.pathPattern.test(pathname)) ?? null
}

/**
 * Backwards-compatible helper for consumers (e.g. command palette) that
 * just need the navigation groups for the current path, without caring
 * about the view metadata.
 *
 * @returns Nav groups for the matched view, or `null` if no nested view
 *          matches (callers should then fall back to root nav groups).
 */
export function getNavGroupsForPath(
  pathname: string,
  t: TFunction
): NavGroup[] | null {
  const view = resolveSidebarView(pathname)
  return view ? view.getNavGroups(t) : null
}
