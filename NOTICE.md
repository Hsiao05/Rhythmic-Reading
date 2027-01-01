# 数据来源与许可

- [UD Chinese GSDSimp](https://github.com/UniversalDependencies/UD_Chinese-GSDSimp) 由 Peng Qi、Koichi Yasuoka 及 UD 贡献者提供。zh_gsdsimp-ud-train、dev、test 三份 .conllu 分别重命名为 train.conllu、dev.conllu、test.conllu。训练标注经特征抽取、逻辑回归、筛选、再训练与量化转为两套模型。
- [UD Chinese GSD](https://github.com/UniversalDependencies/UD_Chinese-GSD) 由 Mo Shen、Ryan McDonald、Daniel Zeman、Peng Qi 及 UD 贡献者提供。zh_gsd-ud-train.conllu 命名为 zh_train.conllu。对齐两库训练集中的等长文本，抽取高一致性繁简字符对。以上派生权重与映射按 [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) 提供。
- [结巴分词词典](https://github.com/fxsjy/jieba/blob/master/jieba/dict.txt) 的 dict.txt 经词频、词长和词类筛选后用于中文阅读分组。Copyright (c) 2013 Sun Junyi，MIT 许可全文见 Jieba-LICENSE.txt 及 engine.js 文件头。
- 仅评估使用的语料来自 [UD Chinese PUD](https://github.com/UniversalDependencies/UD_Chinese-PUD)、[UD English PUD](https://github.com/UniversalDependencies/UD_English-PUD)、[UD English EWT](https://github.com/UniversalDependencies/UD_English-EWT) 和 [UD English GUM](https://github.com/UniversalDependencies/UD_English-GUM)。各库测试文件分别命名为 zh.conllu、en.conllu、ewt.conllu、gum.conllu。原文未随包分发。

本次 0.6.1 构建以 GSDSimp train 的词类及依存关系提取虚词和谓词倾向词表，并用新增词典重叠特征重新训练及量化边界校正权重。这些语料派生数据与繁简映射按 CC BY-SA 4.0 提供。结巴词典原有子集新增双字词频分档，采用原 MIT 许可。评测语料和训练原文不随包分发。
