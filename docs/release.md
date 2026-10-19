# Release

```bash
# 1. merge to main
git checkout main && git pull origin main
git merge --no-ff fix/your-branch

# 2. bump versions
VERSION=v0.1.8
sed -i.bak "s|github.com/zaidfadhil/cerra v.*|github.com/zaidfadhil/cerra $VERSION|" amqp/go.mod redis/go.mod && rm *.bak */*.bak

# 3. tidy, commit
make tidy
git add amqp/go.mod redis/go.mod amqp/go.sum redis/go.sum
git commit -m "bump versions to $VERSION"

# 4. tag
make release-tags VERSION=$VERSION

# 5. push
git push origin main
git push origin --tags
```
