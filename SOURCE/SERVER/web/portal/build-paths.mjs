const buildRoot = new URL('../../../../build/temporary/server-portal/', import.meta.url);

export const portalDist = new URL('dist/', buildRoot);
export const portalCache = new URL('cache/', buildRoot);
export const generatedCatalog = new URL('catalog.generated.json', buildRoot);
