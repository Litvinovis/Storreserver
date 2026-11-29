export const displayVersion = version => {
  const release = /^Storreserver\.(\d+(?:\.\d+)?)$/i.exec(String(version || '').trim())
  return release ? `v.${release[1]}` : version
}
