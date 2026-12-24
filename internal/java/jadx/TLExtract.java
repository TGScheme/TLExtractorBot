import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import jadx.api.CommentsLevel;
import jadx.api.JadxArgs;
import jadx.api.JadxDecompiler;
import jadx.api.JavaClass;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicInteger;

import org.slf4j.LoggerFactory;

public final class TLExtract {
    public static void main(String[] argv) throws Exception {
        ((Logger) LoggerFactory.getLogger(org.slf4j.Logger.ROOT_LOGGER_NAME)).setLevel(Level.ERROR);
        if (argv.length < 4) {
            System.err.println("usage: TLExtract <inputs> <sources-dir> <package-prefixes> <threads>");
            System.exit(2);
        }
        List<File> inputs = new ArrayList<>();
        for (String input : argv[0].split(File.pathSeparator)) {
            inputs.add(new File(input));
        }
        Path sources = Path.of(argv[1]);
        String[] prefixes = argv[2].split(",");
        int threads = Math.max(1, Integer.parseInt(argv[3]));

        JadxArgs args = new JadxArgs();
        args.setInputFiles(inputs);
        args.setOutDir(sources.toFile());
        args.setOutDirSrc(sources.toFile());
        args.setSkipResources(true);
        args.setReplaceConsts(false);
        args.setInlineAnonymousClasses(false);
        args.setCommentsLevel(CommentsLevel.NONE);
        args.setThreadsCount(threads);

        try (JadxDecompiler jadx = new JadxDecompiler(args)) {
            jadx.load();

            List<JavaClass> selected = new ArrayList<>();
            for (JavaClass cls : jadx.getClasses()) {
                for (String prefix : prefixes) {
                    if (cls.getFullName().startsWith(prefix + ".")) {
                        selected.add(cls);
                        break;
                    }
                }
            }
            if (selected.isEmpty()) {
                System.err.println("no class matched " + argv[2]);
                System.exit(1);
            }

            int total = selected.size();
            AtomicInteger done = new AtomicInteger();
            ExecutorService pool = Executors.newFixedThreadPool(threads);
            List<Future<?>> tasks = new ArrayList<>(total);
            for (JavaClass cls : selected) {
                tasks.add(pool.submit(() -> {
                    Path dir = sources.resolve(cls.getPackage().replace('.', File.separatorChar));
                    Files.createDirectories(dir);
                    String code = cls.getCode();
                    if (!code.endsWith("\n")) {
                        code = code + "\n";
                    }
                    Files.writeString(dir.resolve(cls.getName() + ".java"), code, StandardCharsets.UTF_8);
                    int at = done.incrementAndGet();
                    System.out.printf("INFO  - progress: %d of %d (%d%%)%n", at, total, at * 100 / total);
                    return null;
                }));
            }
            pool.shutdown();
            for (Future<?> task : tasks) {
                task.get();
            }
        }
    }
}
