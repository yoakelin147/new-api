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
import { useTranslation } from 'react-i18next'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  formatDynamicUnitPrice,
  type DynamicPriceOptions,
} from '../lib/dynamic-price'
import { stripTrailingZeros } from '../lib/price'
import {
  videoPriceDisplayRows,
  type VideoVisualConfig,
} from '../lib/video-expr'

export function VideoPricingTable({
  config,
  options,
}: {
  config: VideoVisualConfig
  options: DynamicPriceOptions
}) {
  const { t } = useTranslation()
  const format = (price: number) =>
    stripTrailingZeros(formatDynamicUnitPrice(price, options))
  return (
    <div className='flex flex-col gap-2'>
      <div className='overflow-hidden rounded-lg border'>
        <Table className='w-full table-fixed text-xs sm:text-sm'>
          <TableHeader className='bg-muted/40'>
            <TableRow>
              <TableHead className='w-[28%] px-2 py-3 break-words whitespace-normal sm:px-4'>
                {t('Resolution')}
              </TableHead>
              <TableHead className='px-2 py-3 text-right break-words whitespace-normal sm:px-4'>
                {config.no_video_name ?? t('Without reference video')}
              </TableHead>
              <TableHead className='px-2 py-3 text-right break-words whitespace-normal sm:px-4'>
                {config.has_video_name ?? t('With reference video')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {videoPriceDisplayRows(config).map((row) => (
              <TableRow key={row.resolutions.join('/')}>
                <TableCell className='px-2 py-4 font-medium whitespace-normal sm:px-4'>
                  {row.resolutions
                    .map((resolution) =>
                      resolution === 'default' ? t('Default') : resolution
                    )
                    .join(' / ')}
                </TableCell>
                <TableCell className='px-2 py-4 text-right font-mono font-semibold tabular-nums sm:px-4'>
                  {format(row.noVideoPrice)}
                </TableCell>
                <TableCell className='px-2 py-4 text-right font-mono font-semibold tabular-nums sm:px-4'>
                  {format(row.hasVideoPrice)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <p className='text-muted-foreground text-xs'>
        {t('Price unit')}: {options.tokenUnit === 'K' ? '1K' : '1M'}{' '}
        {t('Billed video tokens')}
      </p>
    </div>
  )
}
