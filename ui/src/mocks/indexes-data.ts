import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";
import type { IndexResponse } from "@/api/gen/client/model/indexResponse.ts";
import type { IndexResponseFilesItem } from "@/api/gen/client/model/indexResponseFilesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

// The key that signed an index: its id and fingerprint, or null for an unsigned one.
export type IndexSigner = { id: string; fingerprint: string } | null;

// A stand-in for a file's SHA-256, 64 lowercase hex digits that its text decides: the mock has no
// content to hash, but the same file always gets the same digest, and every file another one.
export function fakeSha256(text: string): string {
  let digest = "";
  for (let round = 0; digest.length < 64; round++) {
    // FNV-1a over the round and the text, 8 hex digits a round.
    let hash = 0x811c9dc5 ^ round;
    for (const char of text) {
      hash = Math.imul(hash ^ (char.codePointAt(0) ?? 0), 0x01000193);
    }
    digest += (hash >>> 0).toString(16).padStart(8, "0");
  }
  return digest;
}

// A file of the index with this path, whose size and digest its path and seed decide.
function indexFile(seed: string, path: string, size: number): IndexResponseFilesItem {
  return { path, size, sha256: fakeSha256(`${seed}/${path}`) };
}

// The files of a deb repository's index, as A7 of the repo-serve PRD lays them out: the Release
// files, signed or not, and Packages, compressed, for amd64 and all.
function debFiles(seed: string, signed: boolean): Array<IndexResponseFilesItem> {
  return [
    ...(signed ? [indexFile(seed, "InRelease", 2841)] : []),
    indexFile(seed, "Release", 1987),
    ...(signed ? [indexFile(seed, "Release.gpg", 833)] : []),
    indexFile(seed, "main/binary-all/Packages.gz", 412),
    indexFile(seed, "main/binary-all/Packages.xz", 448),
    indexFile(seed, "main/binary-amd64/Packages.gz", 1290),
    indexFile(seed, "main/binary-amd64/Packages.xz", 1332),
  ];
}

// The files of an rpm repository's index, as A8 lays them out: repomd.xml, signed or not, and the
// hash-named metadata.
function rpmFiles(seed: string, signed: boolean): Array<IndexResponseFilesItem> {
  const hashed = (name: string, size: number) => {
    const digest = fakeSha256(`${seed}/${name}`);
    return { path: `repodata/${digest}-${name}`, size, sha256: digest };
  };
  return [
    hashed("filelists.xml.gz", 623),
    hashed("other.xml.gz", 571),
    hashed("primary.xml.gz", 1408),
    indexFile(seed, "repodata/repomd.xml", 1544),
    ...(signed
      ? [
          indexFile(seed, "repodata/repomd.xml.asc", 833),
          indexFile(seed, "repodata/repomd.xml.key", 3138),
        ]
      : []),
  ];
}

// The current index of a distribution of repository, as GET …/distributions/{name}/index answers it
// in the mock API, signed by signer: one version, built when the distribution or, later, the
// repository last changed, with the files of the repository's format, ordered by path.
export function mockIndex(
  repository: RepositoryResponse,
  distribution: DistributionResponse,
  signer: IndexSigner,
): IndexResponse {
  const seed = `${repository.id}/${distribution.name ?? ""}/${signer?.id ?? "unsigned"}`;
  const signed = signer !== null;
  const changes = [distribution.createdAt, repository.updatedAt].filter(
    (time): time is string => time !== undefined,
  );
  const builtAt = changes.reduce((latest, time) => (time > latest ? time : latest), "");
  const files = repository.format === "rpm" ? rpmFiles(seed, signed) : debFiles(seed, signed);
  return {
    version: 1,
    builtAt,
    signingKeyId: signer?.id ?? null,
    fingerprint: signer?.fingerprint ?? null,
    files: files.toSorted((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0)),
  };
}
