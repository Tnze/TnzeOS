# Bootstrap

为了实现 Bootstrap，我们需要有一个初始环境，并且该初始环境能构建其自身。

我们用该初始环境构建其自身，然后用该环境构建所需的 host 软件包和 target 软件包。

## Bootstrap 环境应当包含哪些软件？

Bootstrap 包不应当是一个独立的包，而应当是一组软件包，在需要时通过 overlay 技术合并目录使用。
