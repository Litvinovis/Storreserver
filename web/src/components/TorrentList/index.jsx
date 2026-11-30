import { useMemo, useState } from 'react'
import axios from 'axios'
import { useQuery } from 'react-query'
import Typography from '@material-ui/core/Typography'
import { useTranslation } from 'react-i18next'
import TorrentCard from 'components/TorrentCard'
import CircularProgress from '@material-ui/core/CircularProgress'
import TextField from '@material-ui/core/TextField'
import SearchIcon from '@material-ui/icons/Search'
import { TorrentListWrapper, CenteredGrid } from 'components/App/style'

import NoServerConnection from './NoServerConnection'
import AddFirstTorrent from './AddFirstTorrent'
import { SearchFieldWrapper } from './style'

import OfflineToolbar from 'components/OfflineToolbar'
import { useOfflineFilter } from 'components/OfflineToolbar/useOfflineFilter'
import { filterTorrents, OFFLINE_LIBRARY_QUERY, ON_DISK } from 'utils/offline'
import { torrentsHost } from 'utils/Hosts'

const getOfflineLibrary = () => axios.post(torrentsHost(), { action: 'offline_library' }).then(({ data }) => data)

export default function TorrentList({ isOffline, isLoading, sortABC, torrents, sortCategory }) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const onDisk = sortCategory === ON_DISK
  const { data: library, isLoading: libraryLoading, isError: libraryError } = useQuery(
    OFFLINE_LIBRARY_QUERY,
    getOfflineLibrary,
    { enabled: onDisk && !isOffline && !isLoading, refetchInterval: onDisk ? 5000 : false },
  )
  const diskHashes = useMemo(() => new Set((library || []).map(file => file.hash)), [library])
  const { summary, hasOffline, filter, setFilter } = useOfflineFilter(torrents)
  const sortedTorrents = useMemo(() => {
    if (!torrents) return []
    const query = search.trim().toLowerCase()
    const matchesSearch = torrents.filter(
      torrent =>
        (onDisk ? diskHashes.has(torrent.hash) : sortCategory === 'all' || torrent.category === sortCategory) &&
        (!query || [torrent.title, torrent.name].some(name => (name || '').toLowerCase().includes(query))),
    )

    const filtered = onDisk ? matchesSearch : filterTorrents(matchesSearch, filter)

    if (sortABC) {
      return [...filtered].sort((a, b) => (a.title || '').localeCompare(b.title || '') || a.hash.localeCompare(b.hash))
    }

    // Default: keep API order but stabilize by hash to prevent jumping
    return [...filtered].sort((a, b) => {
      const tsA = a.timestamp || 0
      const tsB = b.timestamp || 0
      if (tsA !== tsB) return tsB - tsA
      return a.hash.localeCompare(b.hash)
    })
  }, [torrents, sortCategory, sortABC, search, filter, onDisk, diskHashes])

  if (isLoading || isOffline || (onDisk ? libraryLoading || (libraryError && !library) : !torrents?.length)) {
    return (
      <CenteredGrid>
        {isOffline ? (
          <NoServerConnection />
        ) : isLoading || (onDisk && libraryLoading) ? (
          <CircularProgress color='secondary' />
        ) : onDisk ? (
          <Typography role='alert'>{t('OfflineLibraryError', 'Could not load offline files')}</Typography>
        ) : (
          <AddFirstTorrent />
        )}
      </CenteredGrid>
    )
  }

  return (
    <TorrentListWrapper>
      <SearchFieldWrapper>
        <SearchIcon color='action' />
        <TextField
          id='torrent-search'
          type='search'
          label={t('Search')}
          value={search}
          onChange={event => setSearch(event.target.value)}
          variant='outlined'
          size='small'
          fullWidth
        />
      </SearchFieldWrapper>
      {!onDisk && hasOffline && (
        <div style={{ gridColumn: '1 / -1' }}>
          <OfflineToolbar torrents={torrents} summary={summary} filter={filter} onFilterChange={setFilter} />
        </div>
      )}
      {onDisk && !sortedTorrents.length && (
        <Typography role='status'>
          {diskHashes.size > 0 && search.trim()
            ? t('Torznab.NoResultsFound')
            : t('OfflineLibraryEmpty', 'No saved files')}
        </Typography>
      )}
      {sortedTorrents.map(torrent => (
        <TorrentCard key={torrent.hash} torrent={torrent} />
      ))}
    </TorrentListWrapper>
  )
}
