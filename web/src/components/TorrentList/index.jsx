import { useMemo, useState } from 'react'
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
import { filterTorrents } from 'utils/offline'

export default function TorrentList({ isOffline, isLoading, sortABC, torrents, sortCategory }) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const { summary, hasOffline, filter, setFilter } = useOfflineFilter(torrents)
  const sortedTorrents = useMemo(() => {
    if (!torrents) return []
    const query = search.trim().toLowerCase()
    const matchesSearch = torrents.filter(
      torrent =>
        (sortCategory === 'all' || torrent.category === sortCategory) &&
        (!query || [torrent.title, torrent.name].some(name => (name || '').toLowerCase().includes(query))),
