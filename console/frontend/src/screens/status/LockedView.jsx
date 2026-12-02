import StatusPanel from './StatusPanel'
import StorageIdentityPanel from '../../components/StorageIdentityPanel'
import OrgSuspendedBanner from '../frame/OrgSuspendedBanner'
import ReleaseBanners from '../frame/ReleaseBanners'
import Header from '../frame/Header'

// A locked console: the header (whose computer this is, and the language and
// theme controls), the status page and the storage identity, read-only.
export default function LockedView({ cpStatus, version, hostname, brand }) {
  return <><Header brand={brand} /><OrgSuspendedBanner cpStatus={cpStatus} /><ReleaseBanners status={cpStatus} /><StatusPanel version={version} hostname={hostname} managed locked /><StorageIdentityPanel status={cpStatus?.storage_identity} readOnly /></>
}
