import { ViewList as ViewListIcon } from '@material-ui/icons'
import { useTranslation } from 'react-i18next'
import { StyledMenuButtonWrapper } from 'style/CustomMaterialUiStyles'
import AddDialogButton from 'components/Add'
import OfflineLibraryLink from 'components/OfflineLibraryLink'
import AboutDialog from 'components/About'
import SettingsDialogButton from 'components/Settings'

import StyledPWAFooter from './style'

export default function PWAFooter({ onBackToList, onShowOnDisk, showOnDisk, isOffline, isLoading }) {
  const { t } = useTranslation()

  return (
    <StyledPWAFooter>
      <StyledMenuButtonWrapper onClick={onBackToList}>
        <ViewListIcon />

        <div>{t('Torrents')}</div>
      </StyledMenuButtonWrapper>

      <OfflineLibraryLink
        disabled={isOffline || isLoading}
        selected={showOnDisk}
        onClick={onShowOnDisk}
        inFooter
      />

      <AddDialogButton isOffline={isOffline} isLoading={isLoading} />

      <AboutDialog />

      <SettingsDialogButton isOffline={isOffline} isLoading={isLoading} />
    </StyledPWAFooter>
  )
}
