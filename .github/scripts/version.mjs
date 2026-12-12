import { readFileSync, writeFileSync, appendFileSync } from 'node:fs';

const env = process.env;
const version = env.GITHUB_REF_TYPE === 'tag' ? env.GITHUB_REF_NAME : `v0.0.0-dev.${env.GITHUB_RUN_NUMBER}`;
const match = /^v((?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*))(?:-[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*)?$/.exec(version);
const invalidPrerelease = version.split('-').slice(1).join('-').split('.').some((part) => /^0\d+$/.test(part));
if (!match || invalidPrerelease || match[1].split('.').some((n) => Number(n) > 65535)) {
  throw new Error('Expected a vX.Y.Z tag with optional prerelease suffix and numeric components up to 65535');
}
const repository = env.TBL_UPDATE_REPOSITORY || '';
if (repository && !/^[a-zA-Z0-9][a-zA-Z0-9-]*\/[a-zA-Z0-9_][a-zA-Z0-9_.-]*$/.test(repository)) {
  throw new Error('TBL_UPDATE_REPOSITORY must be owner/repository');
}
const config = JSON.parse(readFileSync('wails.json', 'utf8'));
config.info.productVersion = match[1];
writeFileSync('wails.json', JSON.stringify(config, null, 2));
appendFileSync(env.GITHUB_ENV, `VERSION=${version}\nSHORT_SHA=${env.GITHUB_SHA.slice(0, 7)}\nUPDATE_REPOSITORY=${repository}\n`);
