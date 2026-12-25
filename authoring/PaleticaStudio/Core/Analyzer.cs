namespace PaleticaStudio.Core;

public static class Analyzer
{
    public static Lab[] SourceLabs(ImagePixels image,CancellationToken token)
    {
        int n=image.Width;var labs=new Lab[n*n];
        for(int y=0;y<n;y++){token.ThrowIfCancellationRequested();for(int x=0;x<n;x++){int p=y*n+x,i=p*4;labs[p]=ColourScience.ToLab(image.Bgra[i+2],image.Bgra[i+1],image.Bgra[i]);}}
        var next=new Lab[labs.Length];
        for(int y=0;y<n;y++)
        {
            token.ThrowIfCancellationRequested();
            for(int x=0;x<n;x++)
            {
                int p=y*n+x;var centre=labs[p];double l=0,a=0,b=0,total=0;
                for(int dy=-1;dy<=1;dy++)for(int dx=-1;dx<=1;dx++)
                {
                    var c=labs[Math.Clamp(y+dy,0,n-1)*n+Math.Clamp(x+dx,0,n-1)];
                    double w=(dx==0&&dy==0?2:1)/(1+ColourScience.Distance(centre,c)/45);
                    l+=c.L*w;a+=c.A*w;b+=c.B*w;total+=w;
                }
                next[p]=new(l/total,a/total,b/total);
            }
        }
        return next;
    }
    public static Draft Generate(ImagePixels image,EditorOptions options,RecipeCatalog catalog,IReadOnlyList<Swatch> locks,IProgress<(double,string)>? progress,CancellationToken token)
    {
        if(image.Width!=image.Height)throw new ArgumentException("Кадр должен быть квадратным.");
        if((long)image.Width*image.Height>25_000_000)throw new InvalidOperationException("Для такого кадра требуется слишком много памяти. Выберите размер обработки 2048 или 1600; исходник и кадр сохранятся.");
        var rule=Difficulty.For(options.Number);
        if(options.Number<1||options.ColourCount<2||options.ColourCount>rule.MaxColours)throw new InvalidOperationException("Число оттенков должно быть от 2 до 50.");
        if(locks.Count>options.ColourCount)throw new InvalidOperationException("Закреплённых цветов больше, чем запрошено.");
        foreach(var s in locks)if(!rule.Allows(s.Recipe,options.Number))throw new InvalidOperationException("Закреплённая смесь выходит за пределы 2–5 красок и 30 порций.");
        for(int i=0;i<locks.Count;i++)for(int j=0;j<i;j++)if(ColourScience.DeltaE(locks[i].Recipe.Lab,locks[j].Recipe.Lab)<=3)throw new InvalidOperationException("Закреплённые оттенки слишком близки. Оставьте один или выберите другую смесь.");
        progress?.Report((.04,"Читаем цвет и сохраняем границы…"));var labs=SourceLabs(image,token);
        progress?.Report((.2,"Выделяем основные оттенки…"));var clusters=PaletteBuilder.ClusterImage(labs,options.ColourCount,locks,token);
        progress?.Report((.33,"Подбираем подтверждённые рецепты…"));var palette=PaletteBuilder.Assign(clusters,catalog.Eligible(options.Number),locks,token);
        var targets=palette.Select(s=>s.Recipe.Lab).ToArray();var labels=new byte[labs.Length];
        for(int y=0;y<image.Width;y++){token.ThrowIfCancellationRequested();for(int x=0;x<image.Width;x++){int p=y*image.Width+x;labels[p]=(byte)PaletteBuilder.Nearest(labs[p],targets);}}
        progress?.Report((.52,"Объединяем зерно, сохраняем детали…"));Clean(labels,labs,targets,image.Width,options.MinArea,token);
        var used=labels.Select(v=>(int)v).ToHashSet();
        var keep=Enumerable.Range(0,palette.Count).Where(i=>used.Contains(i)||palette[i].Locked).ToArray();var map=new int[palette.Count];for(int i=0;i<keep.Length;i++)map[keep[i]]=i;
        for(int i=0;i<labels.Length;i++)labels[i]=(byte)map[labels[i]];palette=keep.Select(i=>palette[i]).ToList();
        var draft=new Draft{Side=image.Width,Labels=labels,Palette=palette,SourceLabs=labs};
        progress?.Report((.68,"Строим общие контуры и направления кисти…"));Vectorizer.Rebuild(draft,options,token);
        progress?.Report((1,"Готово"));return draft;
    }
    public static IEnumerable<int> Neighbours(int p,int n)
    {
        if(p%n>0)yield return p-1;if(p%n<n-1)yield return p+1;if(p>=n)yield return p-n;if(p<n*(n-1))yield return p+n;
    }
    public static (List<Patch> Patches,int[] Ids) Components(int[] keys,int n,CancellationToken token)
    {
        var ids=Enumerable.Repeat(-1,keys.Length).ToArray();var result=new List<Patch>();var queue=new int[keys.Length];
        for(int start=0;start<keys.Length;start++)
        {
            if(ids[start]>=0)continue;if(start%n==0)token.ThrowIfCancellationRequested();int id=result.Count,head=0,tail=1;queue[0]=start;ids[start]=id;
            while(head<tail)
            {
                int p=queue[head++],x=p%n;
                void Add(int q){if(ids[q]<0&&keys[q]==keys[p]){ids[q]=id;queue[tail++]=q;}}
                if(x>0)Add(p-1);if(x<n-1)Add(p+1);if(p>=n)Add(p-n);if(p<keys.Length-n)Add(p+n);
            }
            var pixels=new int[tail];Array.Copy(queue,pixels,tail);result.Add(new(){Colour=keys[start],Pixels=pixels,Anchor=start});
        }
        return(result,ids);
    }
    static void Clean(byte[] labels,Lab[] labs,Lab[] targets,int n,double minimum,CancellationToken token)
    {
        if(minimum<=0)return;
        double limit=minimum*n*n/1_000_000.0;
        for(int pass=0;pass<4;pass++)
        {
            var (patches,ids)=Components(labels.Select(v=>(int)v).ToArray(),n,token);int changes=0;
            foreach(int id in Enumerable.Range(0,patches.Count).OrderBy(i=>patches[i].Pixels.Length))
            {
                var patch=patches[id];if(patch.Pixels.Length>=limit)continue;
                int minx=n,miny=n,maxx=0,maxy=0;double l=0,a=0,b=0;
                foreach(int p in patch.Pixels){minx=Math.Min(minx,p%n);maxx=Math.Max(maxx,p%n);miny=Math.Min(miny,p/n);maxy=Math.Max(maxy,p/n);l+=labs[p].L;a+=labs[p].A;b+=labs[p].B;}
                var mean=new Lab(l/patch.Pixels.Length,a/patch.Pixels.Length,b/patch.Pixels.Length);
                var votes=new Dictionary<int,int>();foreach(int p in patch.Pixels)foreach(int q in Neighbours(p,n))if(ids[q]!=id){int c=labels[q];votes[c]=votes.GetValueOrDefault(c)+1;}
                if(votes.Count==0)continue;
                int best=votes.OrderBy(kv=>ColourScience.Distance(mean,targets[kv.Key])+160.0/(1+kv.Value)).First().Key;
                double w=maxx-minx+1,h=maxy-miny+1;var contrast=ColourScience.DeltaE(targets[patch.Colour],targets[best]);
                bool thin=Math.Max(w,h)>24*n/1000.0&&Math.Max(w,h)/Math.Max(1,Math.Min(w,h))>4;
                if(thin||(contrast>20&&patch.Pixels.Length>Math.Max(8,limit*.12)))continue;
                foreach(int p in patch.Pixels)labels[p]=(byte)best;changes++;
            }
            if(changes==0)break;
        }
    }
    public static void MergeColour(Draft draft,int remove,int into)
    {
        if(remove==into||remove<0||into<0||remove>=draft.Palette.Count||into>=draft.Palette.Count)throw new ArgumentException("Выберите два разных цвета.");
        for(int i=0;i<draft.Labels.Length;i++){int c=draft.Labels[i];if(c==remove)c=into;if(c>remove)c--;draft.Labels[i]=(byte)c;}
        draft.Palette.RemoveAt(remove);
    }
}
