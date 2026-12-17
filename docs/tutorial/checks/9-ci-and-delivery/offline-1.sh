# What a repository may choose in its .ci.yaml: three keys, and anything else fails the run
grep -E 'chooses only|^(context|containerfile|image)=' platform/ci/files/settings.sh
# expect: context, containerfile and image
