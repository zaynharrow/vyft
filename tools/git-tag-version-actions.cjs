const { VersionActions } = require("nx/release");

// For projects without a package.json: the version lives only in the git tag.
module.exports = class GitTagVersionActions extends VersionActions {
  validManifestFilenames = null;

  async validate() {}

  async readCurrentVersionFromSourceManifest() {
    return null;
  }

  async readCurrentVersionFromRegistry() {
    return null;
  }

  async readCurrentVersionOfDependency() {
    return { currentVersion: null, dependencyCollection: null };
  }

  async updateProjectVersion() {
    return [];
  }

  async updateProjectDependencies() {
    return [];
  }
};
