import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Badge } from '@/components/ui/badge'
import { Card, CardHeader, CardContent, CardTitle } from '@/components/ui/card'
import {
  Table,
  TableHeader,
  TableHead,
  TableRow,
  TableBody,
  TableCell,
} from '@/components/ui/table'
import { PaginatedGroups } from './group-pagination'
import type { AgentProfile } from './organization-groups'

export function ContractRates(props: {
  profile?: AgentProfile
  loading: boolean
  groups: [string, { cost: number }][]
}) {
  const { t } = useTranslation()
  return (
    <Card className='shadow-none'>
      <CardHeader className='flex flex-wrap items-center justify-between gap-3'>
        <CardTitle>{t('Group pricing')}</CardTitle>
        <Link
          to='/agents/$section'
          params={{ section: 'billing' }}
          className='border-border bg-background hover:bg-muted focus-visible:ring-ring inline-flex h-8 items-center gap-2 rounded-lg border px-3 text-sm font-medium focus-visible:ring-2'
        >
          {t('Platform reconciliation')}
          <ArrowRight className='size-4' aria-hidden='true' />
        </Link>
      </CardHeader>
      <CardContent>
        {props.loading ? (
          <p role='status' className='text-muted-foreground text-sm'>
            {t('Loading...')}
          </p>
        ) : (
          props.profile && (
            <PaginatedGroups
              groups={props.groups}
              pageSize={5}
              keywords={([name]) => name}
            >
              {(visible) => (
                <Table>
                  <TableHeader className='bg-muted/40'>
                    <TableRow>
                      <TableHead>{t('Group')}</TableHead>
                      <TableHead className='text-end'>
                        {t('Contract rate')}
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {visible.map(([name, policy]) => (
                      <TableRow key={name}>
                        <TableCell className='font-medium'>
                          {name}
                          {name === props.profile?.default_group && (
                            <Badge variant='secondary' className='ms-2'>
                              {t('Default')}
                            </Badge>
                          )}
                        </TableCell>
                        <TableCell className='text-end font-mono tabular-nums'>
                          {policy.cost}×
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </PaginatedGroups>
          )
        )}
      </CardContent>
    </Card>
  )
}
